package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/accounts"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/passkey"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/security"
	"github.com/gin-gonic/gin"
)

const maxSensitiveAuthBodyBytes = 64 << 10

var errSensitiveBodyTooLarge = errors.New("request body too large")

func RequireRemoteOrigin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !security.RemoteOriginAllowed(c.Request) {
			RespondError(c, http.StatusForbidden, "Cross-origin requests are not allowed")
			c.Abort()
			return
		}
		c.Next()
	}
}

func RequireSensitive2FA() gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := VerifySensitive2FA(c); err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, errSensitiveBodyTooLarge) {
				status = http.StatusRequestEntityTooLarge
			}
			RespondError(c, status, err.Error())
			c.Abort()
			return
		}
		// 标记本请求已通过敏感操作校验，避免下游（RPC 边界）重复校验。
		c.Set("sensitive_2fa_verified", true)
		c.Next()
	}
}

// VerifySensitive2FACore 传输无关的 2FA 校验核心。
// 输入原始值:userUUID、2FA code、是否为 API Key。
// API Key 豁免;未启用 2FA 的用户放行;其余需要有效 code。
func VerifySensitive2FACore(userUUID, code string, isAPIKey bool) error {
	if isAPIKey {
		return nil
	}
	if userUUID == "" {
		return err2FARequired()
	}
	user, err := accounts.GetUserByUUID(userUUID)
	if err != nil {
		return err
	}
	if user.TwoFactor == "" {
		return nil
	}
	if code == "" {
		return err2FARequired()
	}
	valid, err := accounts.Verify2Fa(userUUID, code)
	if err != nil {
		return err
	}
	if !valid {
		return err2FAInvalid()
	}
	return nil
}

// VerifySensitive2FA gin 适配层:从 gin.Context 提取参数后委托核心校验。
// 已启用 2FA 时，通行密钥断言可以代替动态口令。
func VerifySensitive2FA(c *gin.Context) error {
	_, isAPIKey := c.Get("api_key")
	uuidRaw, _ := c.Get("uuid")
	uuid, _ := uuidRaw.(string)
	bodyBytes, err := peekRequestBody(c)
	if err != nil {
		return err
	}
	if ceremonyID, credential, ok := getPasskeyAssertionFromBody(bodyBytes); ok {
		if isAPIKey {
			return nil
		}
		if uuid == "" {
			return err2FARequired()
		}
		user, err := accounts.GetUserByUUID(uuid)
		if err != nil {
			return err
		}
		if user.TwoFactor == "" {
			return nil
		}
		return passkey.FinishUserAssertion(c, uuid, ceremonyID, credential)
	}
	return VerifySensitive2FACore(uuid, get2FACodeFromBody(c, bodyBytes), isAPIKey)
}

func get2FACodeFromBody(c *gin.Context, bodyBytes []byte) string {
	if code, ok := c.Get("2fa_code"); ok {
		if codeString, ok := code.(string); ok && codeString != "" {
			return codeString
		}
	}
	if code := c.GetHeader("X-2FA-Code"); code != "" {
		return code
	}
	if code := c.GetHeader("X-Two-Factor-Code"); code != "" {
		return code
	}
	if len(bodyBytes) == 0 {
		return ""
	}
	var body map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &body); err != nil {
		return ""
	}
	for _, key := range []string{"2fa_code", "two_factor_code", "otp"} {
		if value, ok := body[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

func getPasskeyAssertionFromBody(bodyBytes []byte) (string, json.RawMessage, bool) {
	ceremonyID, credential := passkeyAssertionFromBody(bodyBytes)
	if ceremonyID == "" && len(credential) == 0 {
		return "", nil, false
	}
	return ceremonyID, credential, true
}

func peekRequestBody(c *gin.Context) ([]byte, error) {
	if c == nil || c.Request == nil || c.Request.Body == nil || c.Request.Method == http.MethodGet {
		return nil, nil
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(c.Request.Body, maxSensitiveAuthBodyBytes+1))
	if err != nil {
		return nil, nil
	}
	if len(bodyBytes) > maxSensitiveAuthBodyBytes {
		return nil, errSensitiveBodyTooLarge
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	return bodyBytes, nil
}

func passkeyAssertionFromBody(bodyBytes []byte) (string, json.RawMessage) {
	if len(bytes.TrimSpace(bodyBytes)) == 0 {
		return "", nil
	}
	var body struct {
		CeremonyID string          `json:"ceremony_id"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := json.Unmarshal(bodyBytes, &body); err != nil {
		return "", nil
	}
	credential := bytes.TrimSpace(body.Credential)
	if len(credential) == 0 || bytes.Equal(credential, []byte("null")) {
		credential = nil
	}
	return strings.TrimSpace(body.CeremonyID), credential
}

func err2FARequired() error {
	return &sensitive2FAError{"2FA code is required"}
}

func err2FAInvalid() error {
	return &sensitive2FAError{"Invalid 2FA code"}
}

type sensitive2FAError struct {
	message string
}

func (e *sensitive2FAError) Error() string {
	return e.message
}

package inboundcfg

import "fmt"

type FallbackLimit struct {
	AfterBytes       *int64 `json:"afterBytes,omitempty"`
	BytesPerSec      *int64 `json:"bytesPerSec,omitempty"`
	BurstBytesPerSec *int64 `json:"burstBytesPerSec,omitempty"`
}

type SecurityOptions struct {
	TLSMinVersion                string         `json:"tls_min_version,omitempty"`
	TLSMaxVersion                string         `json:"tls_max_version,omitempty"`
	TLSRejectUnknownSNI          *bool          `json:"tls_reject_unknown_sni,omitempty"`
	TLSSessionResumption         *bool          `json:"tls_session_resumption,omitempty"`
	RealityMaxTimeDiff           *int64         `json:"reality_max_time_diff,omitempty"` // milliseconds
	RealityLimitFallbackUpload   *FallbackLimit `json:"reality_limit_fallback_upload,omitempty"`
	RealityLimitFallbackDownload *FallbackLimit `json:"reality_limit_fallback_download,omitempty"`
}

func (s SecurityOptions) ValidateSecurity(security, core, protocol, fingerprint string, outbound bool) error {
	versions := map[string]int{"": 0, "1.0": 10, "1.1": 11, "1.2": 12, "1.3": 13}
	min, ok := versions[s.TLSMinVersion]
	if !ok {
		return fmt.Errorf("invalid tls_min_version")
	}
	max, ok := versions[s.TLSMaxVersion]
	if !ok || min > 0 && max > 0 && min > max {
		return fmt.Errorf("invalid tls_max_version")
	}
	hasTLS := min > 0 || max > 0 || s.TLSRejectUnknownSNI != nil || s.TLSSessionResumption != nil
	hasReality := s.RealityMaxTimeDiff != nil || s.RealityLimitFallbackUpload != nil || s.RealityLimitFallbackDownload != nil
	if hasTLS && security != "tls" {
		return fmt.Errorf("TLS options require TLS security")
	}
	if hasReality && (security != "reality" || outbound) {
		return fmt.Errorf("REALITY server options require an inbound with REALITY")
	}
	if outbound && s.TLSRejectUnknownSNI != nil {
		return fmt.Errorf("rejectUnknownSni is server-only")
	}
	if core == "sing-box" && (s.TLSRejectUnknownSNI != nil || s.TLSSessionResumption != nil || s.RealityLimitFallbackUpload != nil || s.RealityLimitFallbackDownload != nil) {
		return fmt.Errorf("selected security options require Xray")
	}
	// Both cores' uTLS paths own their ClientHello version/session behavior.
	if outbound && fingerprint != "" && protocol != "tuic" && protocol != "hysteria2" && (min > 0 || max > 0 || s.TLSSessionResumption != nil) {
		return fmt.Errorf("TLS version/session overrides require native TLS (disable the uTLS fingerprint)")
	}
	if (protocol == "tuic" || protocol == "hysteria2") && (max > 0 && max < 13) {
		return fmt.Errorf("QUIC requires TLS 1.3")
	}
	if s.RealityMaxTimeDiff != nil && (*s.RealityMaxTimeDiff < 0 || *s.RealityMaxTimeDiff > 9223372036854) {
		return fmt.Errorf("invalid reality_max_time_diff")
	}
	for _, l := range []*FallbackLimit{s.RealityLimitFallbackUpload, s.RealityLimitFallbackDownload} {
		if l != nil {
			for _, v := range []*int64{l.AfterBytes, l.BytesPerSec, l.BurstBytesPerSec} {
				if v != nil && (*v < 0 || *v > 9007199254740991) {
					return fmt.Errorf("invalid REALITY fallback limit")
				}
			}
		}
	}
	return nil
}

func (s SecurityOptions) ApplyXrayTLS(tls map[string]any) {
	if s.TLSMinVersion != "" {
		tls["minVersion"] = s.TLSMinVersion
	}
	if s.TLSMaxVersion != "" {
		tls["maxVersion"] = s.TLSMaxVersion
	}
	if s.TLSRejectUnknownSNI != nil {
		tls["rejectUnknownSni"] = *s.TLSRejectUnknownSNI
	}
	if s.TLSSessionResumption != nil {
		tls["enableSessionResumption"] = *s.TLSSessionResumption
	}
}

func (s SecurityOptions) ApplyXrayReality(r map[string]any) {
	if s.RealityMaxTimeDiff != nil {
		r["maxTimeDiff"] = *s.RealityMaxTimeDiff
	}
	if s.RealityLimitFallbackUpload != nil {
		r["limitFallbackUpload"] = s.RealityLimitFallbackUpload
	}
	if s.RealityLimitFallbackDownload != nil {
		r["limitFallbackDownload"] = s.RealityLimitFallbackDownload
	}
}

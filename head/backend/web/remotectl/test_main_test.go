package remotectl

import (
	"os"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/instancekey"
)

func TestMain(m *testing.M) {
	cleanup := instancekey.SetupTempFileForTest()
	code := m.Run()
	cleanup()
	os.Exit(code)
}

package subtpl

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestShadowrocketConfigurationPreservesFileWithoutInjectingNodes(t *testing.T) {
	tpl := DefaultTemplate("shadowrocket")
	tpl.Content = "\ufeff# config\r\n[General]\r\ndns-server = system\r\n[Rule]\r\nFINAL,PROXY\r\n[Host]\r\nexample.test = 127.0.0.1\r\n"
	doc, err := Render("shadowrocket-config", tpl, exampleNodes(), []string{"invalid-node"})
	require.NoError(t, err)
	require.Equal(t, tpl.Content, doc.Body)
	require.Empty(t, doc.Warnings)
	require.NotContains(t, doc.Body, "test-pass")
	_, err = Render("surge", tpl, nil, nil)
	require.Error(t, err)
	for _, content := range []string{"", "<html>not a config</html>", "[Rule]\nFINAL,DIRECT", "[General]\n[Rule]\n\x00", "[General]\n[Rule]\n\xff", strings.Repeat("a", 1024*1024+1)} {
		_, err := Prepare("shadowrocket", content)
		require.Error(t, err)
	}
}

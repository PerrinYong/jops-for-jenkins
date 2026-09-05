package jenkins

import (
	"encoding/xml"
	"testing"
)

func TestRenderPipelinePreservesSourceAndSandbox(t *testing.T) {
	script := []byte("node('windows') { echo '中文 & <build>'; if (2 > 1) { echo \"ok\" } }\r\n")
	data, err := RenderPipeline(script)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Definition struct {
			Script  string `xml:"script"`
			Sandbox bool   `xml:"sandbox"`
		} `xml:"definition"`
	}
	if err := xml.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if config.Definition.Script != string(script) || !config.Definition.Sandbox {
		t.Fatal("source changed or sandbox disabled")
	}
	for _, invalid := range [][]byte{nil, []byte(" \n"), {0xff}, []byte("echo '\x00'")} {
		if _, err := RenderPipeline(invalid); err == nil {
			t.Fatal("accepted invalid source")
		}
	}
}

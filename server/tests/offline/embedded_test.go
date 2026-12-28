//go:build webui

package offline_test

import (
	"bytes"
	"io/fs"
	"regexp"
	"testing"

	"github.com/q4speed/1panel-dsh/server/backend/webui"
)

func TestEmbeddedPages(t *testing.T) {
	assets := webui.Assets()
	links := regexp.MustCompile(`(?:href|src)="([^"]+)"`)
	for dir, entry := range map[string]string{"portal": "index.html", "console": "console.html"} {
		root := "dist/" + dir + "/"
		html, err := fs.ReadFile(assets, root+entry)
		if err != nil {
			t.Fatal(err)
		}
		refs := links.FindAllSubmatch(html, -1)
		if len(refs) == 0 {
			t.Errorf("missing assets in %s", entry)
		}
		for _, ref := range refs {
			if !bytes.HasPrefix(ref[1], []byte("./assets/")) {
				t.Errorf("nonlocal asset %s", ref[1])
				continue
			}
			if _, err = fs.Stat(assets, root+string(ref[1][2:])); err != nil {
				t.Error(err)
			}
		}
	}
}

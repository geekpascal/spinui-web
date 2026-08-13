package tools

import (
	"regexp"
	"strings"
	"testing"
)

// Every URL the assets guidance hands out was checked against the live host.
// If one of these dies the same way source.unsplash.com did, generated apps
// silently ship broken images — so the hosts are pinned here deliberately.
func TestDesignAssetsOffersOnlyLiveHosts(t *testing.T) {
	guidance := designGuidance("assets", "plain-html", "", "")

	for _, host := range []string{
		"picsum.photos",
		"api.dicebear.com",
		"ui-avatars.com",
		"transparenttextures.com",
		"placehold.co",
	} {
		if !strings.Contains(guidance, host) {
			t.Errorf("assets guidance is missing %s", host)
		}
	}

	if !strings.Contains(guidance, "source.unsplash.com is DISCONTINUED") {
		t.Error("assets guidance must warn that source.unsplash.com is dead")
	}
	if strings.Contains(guidance, "https://source.unsplash.com") {
		t.Error("assets guidance must never hand out a source.unsplash.com URL")
	}
}

func TestDesignAssetsAliases(t *testing.T) {
	want := designGuidance("assets", "", "", "")
	for _, alias := range []string{"images", "media"} {
		if got := designGuidance(alias, "", "", ""); got != want {
			t.Errorf("aspect %q should return the assets guidance", alias)
		}
	}
}

func TestDesignToolAdvertisesAssets(t *testing.T) {
	r := &Registry{}
	tool := r.DesignTool()
	if !strings.Contains(tool.Description, "assets") {
		t.Error("tool description should point models at aspect='assets'")
	}
	params, _ := tool.Parameters["properties"].(map[string]any)
	aspect, _ := params["aspect"].(map[string]any)
	desc, _ := aspect["description"].(string)
	if !strings.Contains(desc, "'assets'") {
		t.Error("aspect enum description should list 'assets'")
	}
}

// The chat-wallpaper case from the WhatsApp-clone report: the model drew its
// own background instead of using a tile, because nothing told it a tile URL
// existed. The recipe has to be in the guidance, not just the host name.
func TestDesignAssetsCoversRepeatingBackgrounds(t *testing.T) {
	guidance := designGuidance("assets", "", "", "")
	if !strings.Contains(guidance, "background-repeat: repeat") {
		t.Error("assets guidance should show the tiling background recipe")
	}
	if !regexp.MustCompile(`transparenttextures\.com/patterns/\w+\.png`).MatchString(guidance) {
		t.Error("assets guidance should include a concrete pattern URL")
	}
}

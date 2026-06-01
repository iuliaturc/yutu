// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package communityPost

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const fixtureHTML = `<!doctype html><html><body><script>
var ytInitialData = {
  "contents": {
    "twoColumnBrowseResultsRenderer": {
      "tabs": [{
        "tabRenderer": {
          "content": {
            "sectionListRenderer": {
              "contents": [{
                "itemSectionRenderer": {
                  "contents": [{
                    "backstagePostThreadRenderer": {
                      "post": {
                        "backstagePostRenderer": {
                          "postId": "UgkxTR8oVPWOepiRmKcwEQzT6kcsO0p9ur5C",
                          "authorText": {"runs": [{"text": "Test Channel"}]},
                          "authorEndpoint": {"browseEndpoint": {"browseId": "UC123"}},
                          "publishedTimeText": {"runs": [{"text": "2 days ago"}]},
                          "contentText": {"runs": [{"text": "Hello "}, {"text": "community"}]},
                          "voteCount": {"simpleText": "1.2K"},
                          "actionButtons": {"commentActionButtonsRenderer": {"replyCount": {"simpleText": "34"}}},
                          "backstageAttachment": {
                            "postMultiImageRenderer": {
                              "images": [{
                                "backstageImageRenderer": {
                                  "image": {"thumbnails": [{"url": "https://i.ytimg.com/image.jpg", "width": 640, "height": 360}]}
                                }
                              }]
                            },
                            "videoRenderer": {
                              "videoId": "abc123",
                              "title": {"runs": [{"text": "Attached video"}]},
                              "thumbnail": {"thumbnails": [{"url": "https://i.ytimg.com/thumb.jpg"}]}
                            },
                            "pollRenderer": {
                              "choices": [
                                {"text": {"runs": [{"text": "One"}]}},
                                {"text": {"simpleText": "Two"}}
                              ]
                            }
                          }
                        }
                      }
                    }
                  }]
                }
              }]
            }
          }
        }
      }]
    }
  }
};
</script></body></html>`

func TestFetchCommunityPost(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/post/UgkxTR8oVPWOepiRmKcwEQzT6kcsO0p9ur5C" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(fixtureHTML))
	}))
	defer ts.Close()

	input := NewCommunityPost(
		WithPostID("UgkxTR8oVPWOepiRmKcwEQzT6kcsO0p9ur5C"),
		WithWebBaseURL(ts.URL),
	)

	post, err := input.Fetch()
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}

	if post.ID != "UgkxTR8oVPWOepiRmKcwEQzT6kcsO0p9ur5C" {
		t.Fatalf("unexpected post ID: %s", post.ID)
	}
	if post.Author != "Test Channel" || post.AuthorChannelID != "UC123" {
		t.Fatalf("unexpected author: %#v", post)
	}
	if post.Text != "Hello community" {
		t.Fatalf("unexpected text: %q", post.Text)
	}
	if len(post.Images) != 1 || post.Images[0].URL != "https://i.ytimg.com/image.jpg" {
		t.Fatalf("unexpected images: %#v", post.Images)
	}
	if len(post.Videos) != 1 || post.Videos[0].ID != "abc123" {
		t.Fatalf("unexpected videos: %#v", post.Videos)
	}
	if len(post.Polls) != 1 || strings.Join(post.Polls[0].Choices, ",") != "One,Two" {
		t.Fatalf("unexpected polls: %#v", post.Polls)
	}
}

func TestGetJSONOutput(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixtureHTML))
	}))
	defer ts.Close()

	input := NewCommunityPost(
		WithURL(ts.URL+"/post/UgkxTR8oVPWOepiRmKcwEQzT6kcsO0p9ur5C?si=ignored"),
		WithOutput("json"),
	)

	var out bytes.Buffer
	if err := input.Get(&out); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !strings.Contains(out.String(), `"source": "youtube-web"`) {
		t.Fatalf("expected json source, got %s", out.String())
	}
	if strings.Contains(out.String(), "si=ignored") {
		t.Fatalf("expected share query to be stripped, got %s", out.String())
	}
}

func TestFetchMissingInitialData(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html></html>`))
	}))
	defer ts.Close()

	input := NewCommunityPost(WithURL(ts.URL + "/post/UgkxMissing"))
	_, err := input.Fetch()
	if err == nil || !strings.Contains(err.Error(), errMissingInitialData.Error()) {
		t.Fatalf("Fetch() error = %v, want missing initial data", err)
	}
}

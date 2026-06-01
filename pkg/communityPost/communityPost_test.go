// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package communityPost

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const fixtureHTML = `<!doctype html><html><body><script>
ytcfg.set({"INNERTUBE_API_KEY":"test-key","INNERTUBE_CONTEXT":{"client":{"hl":"en","clientName":"WEB","clientVersion":"test-version"}}});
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
              },
              {
                "itemSectionRenderer": {
                  "contents": [{
                    "continuationItemRenderer": {
                      "continuationEndpoint": {
                        "continuationCommand": {
                          "token": "top-token"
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

const topLevelCommentsResponse = `{
  "onResponseReceivedEndpoints": [{
    "reloadContinuationItemsCommand": {
      "targetId": "comments-section",
      "continuationItems": [{
        "commentsHeaderRenderer": {
          "commentsCount": {"simpleText": "2"}
        }
      }]
    }
  }, {
    "reloadContinuationItemsCommand": {
      "targetId": "comments-section",
      "continuationItems": [{
        "commentThreadRenderer": {
          "commentViewModel": {"commentViewModel": {"commentKey": "key-1", "commentId": "comment-1"}},
          "replies": {
            "commentRepliesRenderer": {
              "targetId": "comment-replies-item-comment-1",
              "subThreads": [{
                "continuationItemRenderer": {
                  "continuationEndpoint": {
                    "continuationCommand": {"token": "reply-token"}
                  }
                }
              }]
            }
          }
        }
      }, {
        "commentThreadRenderer": {
          "commentViewModel": {"commentViewModel": {"commentKey": "key-2", "commentId": "comment-2"}}
        }
      }]
    }
  }],
  "frameworkUpdates": {
    "entityBatchUpdate": {
      "mutations": [{
        "payload": {
          "commentEntityPayload": {
            "key": "key-1",
            "properties": {
              "commentId": "comment-1",
              "content": {"content": "First comment"},
              "publishedTime": "1 day ago",
              "replyLevel": 0
            },
            "author": {"channelId": "UC1", "displayName": "@first"},
            "toolbar": {"likeCountNotliked": "7", "replyCount": "1"}
          }
        }
      }, {
        "payload": {
          "commentEntityPayload": {
            "key": "key-2",
            "properties": {
              "commentId": "comment-2",
              "content": {"content": "Second comment"},
              "publishedTime": "2 days ago",
              "replyLevel": 0
            },
            "author": {"channelId": "UC2", "displayName": "@second"},
            "toolbar": {"likeCountNotliked": "", "replyCountA11y": "0 replies"}
          }
        }
      }]
    }
  }
}`

const replyCommentsResponse = `{
  "onResponseReceivedEndpoints": [{
    "appendContinuationItemsAction": {
      "targetId": "comment-replies-item-comment-1",
      "continuationItems": [{
        "commentThreadRenderer": {
          "commentViewModel": {"commentViewModel": {"commentKey": "reply-key-1", "commentId": "comment-1.reply-1"}}
        }
      }]
    }
  }],
  "frameworkUpdates": {
    "entityBatchUpdate": {
      "mutations": [{
        "payload": {
          "commentEntityPayload": {
            "key": "reply-key-1",
            "properties": {
              "commentId": "comment-1.reply-1",
              "content": {"content": "Nested reply"},
              "publishedTime": "12 hours ago",
              "replyLevel": 1
            },
            "author": {"channelId": "UC3", "displayName": "@reply"},
            "toolbar": {"likeCountNotliked": "3", "replyCountA11y": "0 replies"}
          }
        }
      }]
    }
  }
}`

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

func TestFetchCommunityPostCommentsAndReplies(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/post/UgkxTR8oVPWOepiRmKcwEQzT6kcsO0p9ur5C":
			_, _ = w.Write([]byte(fixtureHTML))
		case "/youtubei/v1/browse":
			if r.URL.Query().Get("key") != "test-key" {
				t.Fatalf("unexpected api key: %s", r.URL.RawQuery)
			}
			var body struct {
				Continuation string `json:"continuation"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode continuation request: %v", err)
			}
			switch body.Continuation {
			case "top-token":
				_, _ = w.Write([]byte(topLevelCommentsResponse))
			case "reply-token":
				_, _ = w.Write([]byte(replyCommentsResponse))
			default:
				t.Fatalf("unexpected continuation token: %s", body.Continuation)
			}
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer ts.Close()

	input := NewCommunityPost(
		WithPostID("UgkxTR8oVPWOepiRmKcwEQzT6kcsO0p9ur5C"),
		WithWebBaseURL(ts.URL),
		WithIncludeComments(true),
		WithIncludeReplies(true),
		WithMaxResults(2),
		WithMaxReplies(5),
	)

	post, err := input.Fetch()
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if post.CommentCount != "2" {
		t.Fatalf("unexpected comment count: %q", post.CommentCount)
	}
	if len(post.Comments) != 2 {
		t.Fatalf("expected 2 comments, got %#v", post.Comments)
	}
	if post.Comments[0].ID != "comment-1" || post.Comments[0].Text != "First comment" {
		t.Fatalf("unexpected first comment: %#v", post.Comments[0])
	}
	if post.Comments[0].LikeCount != "7" || post.Comments[0].ReplyCount != "1" {
		t.Fatalf("unexpected first comment counts: %#v", post.Comments[0])
	}
	if len(post.Comments[0].Replies) != 1 {
		t.Fatalf("expected 1 reply, got %#v", post.Comments[0].Replies)
	}
	reply := post.Comments[0].Replies[0]
	if reply.ID != "comment-1.reply-1" || reply.ParentID != "comment-1" || reply.Text != "Nested reply" {
		t.Fatalf("unexpected reply: %#v", reply)
	}
	if post.Comments[1].ID != "comment-2" || post.Comments[1].Text != "Second comment" {
		t.Fatalf("unexpected second comment: %#v", post.Comments[1])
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

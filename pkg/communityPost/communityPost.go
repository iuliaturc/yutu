// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package communityPost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/common"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/jedib0t/go-pretty/v6/table"
)

var (
	errGetCommunityPost   = errors.New("failed to get community post")
	errMissingPostLocator = errors.New("url or post_id is required")
	errMissingInitialData = errors.New("ytInitialData was not found")
	errMissingPost        = errors.New("community post was not found in ytInitialData")
	errMissingWebConfig   = errors.New("ytcfg web config was not found")
)

const defaultWebBaseURL = "https://www.youtube.com"

type CommunityPost struct {
	*common.Fields
	URL             string       `yaml:"url" json:"url,omitempty"`
	PostID          string       `yaml:"post_id" json:"post_id,omitempty"`
	IncludeComments bool         `yaml:"include_comments" json:"include_comments,omitempty"`
	IncludeReplies  bool         `yaml:"include_replies" json:"include_replies,omitempty"`
	MaxReplies      int64        `yaml:"max_replies" json:"max_replies,omitempty"`
	WebBaseURL      string       `yaml:"-" json:"-"`
	HTTPClient      *http.Client `yaml:"-" json:"-"`
}

type Post struct {
	ID              string    `yaml:"id" json:"id,omitempty"`
	URL             string    `yaml:"url" json:"url,omitempty"`
	Author          string    `yaml:"author" json:"author,omitempty"`
	AuthorChannelID string    `yaml:"author_channel_id" json:"author_channel_id,omitempty"`
	PublishedText   string    `yaml:"published_text" json:"published_text,omitempty"`
	Text            string    `yaml:"text" json:"text,omitempty"`
	VoteCount       string    `yaml:"vote_count" json:"vote_count,omitempty"`
	ReplyCount      string    `yaml:"reply_count" json:"reply_count,omitempty"`
	CommentCount    string    `yaml:"comment_count" json:"comment_count,omitempty"`
	Comments        []Comment `yaml:"comments,omitempty" json:"comments,omitempty"`
	Images          []Image   `yaml:"images,omitempty" json:"images,omitempty"`
	Videos          []Video   `yaml:"videos,omitempty" json:"videos,omitempty"`
	Polls           []Poll    `yaml:"polls,omitempty" json:"polls,omitempty"`
	Source          string    `yaml:"source" json:"source,omitempty"`
}

type Comment struct {
	ID              string    `yaml:"id" json:"id,omitempty"`
	ParentID        string    `yaml:"parent_id" json:"parent_id,omitempty"`
	Author          string    `yaml:"author" json:"author,omitempty"`
	AuthorChannelID string    `yaml:"author_channel_id" json:"author_channel_id,omitempty"`
	Text            string    `yaml:"text" json:"text,omitempty"`
	PublishedText   string    `yaml:"published_text" json:"published_text,omitempty"`
	LikeCount       string    `yaml:"like_count" json:"like_count,omitempty"`
	ReplyCount      string    `yaml:"reply_count" json:"reply_count,omitempty"`
	ReplyLevel      int64     `yaml:"reply_level" json:"reply_level,omitempty"`
	Replies         []Comment `yaml:"replies,omitempty" json:"replies,omitempty"`
}

type Image struct {
	URL    string `yaml:"url" json:"url,omitempty"`
	Width  int64  `yaml:"width,omitempty" json:"width,omitempty"`
	Height int64  `yaml:"height,omitempty" json:"height,omitempty"`
}

type Video struct {
	ID        string `yaml:"id" json:"id,omitempty"`
	Title     string `yaml:"title" json:"title,omitempty"`
	Thumbnail string `yaml:"thumbnail,omitempty" json:"thumbnail,omitempty"`
}

type Poll struct {
	Choices []string `yaml:"choices,omitempty" json:"choices,omitempty"`
}

type ICommunityPost interface {
	Fetch() (*Post, error)
	Get(io.Writer) error
}

type Option func(*CommunityPost)

func NewCommunityPost(opts ...Option) ICommunityPost {
	c := &CommunityPost{
		Fields:     &common.Fields{},
		WebBaseURL: defaultWebBaseURL,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func (c *CommunityPost) Fetch() (*Post, error) {
	c.ensureFields()
	postURL, postID, err := c.resolveURL()
	if err != nil {
		return nil, err
	}

	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, postURL, nil)
	if err != nil {
		return nil, errors.Join(errGetCommunityPost, err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; yutu/1.0)")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	res, err := client.Do(req)
	if err != nil {
		return nil, errors.Join(errGetCommunityPost, err)
	}
	defer res.Body.Close()

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return nil, errors.Join(errGetCommunityPost, fmt.Errorf("unexpected status %s", res.Status))
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, errors.Join(errGetCommunityPost, err)
	}
	html := string(body)

	initialData, err := extractInitialData(html)
	if err != nil {
		return nil, errors.Join(errGetCommunityPost, err)
	}

	renderer := findPostRenderer(initialData, postID)
	if renderer == nil {
		return nil, errors.Join(errGetCommunityPost, errMissingPost)
	}

	post := parsePostRenderer(renderer)
	if post.ID == "" {
		post.ID = postID
	}
	post.URL = postURL
	post.Source = "youtube-web"
	if c.IncludeComments {
		cfg, err := extractWebConfig(html)
		if err != nil {
			return nil, errors.Join(errGetCommunityPost, err)
		}
		comments, count, err := c.fetchComments(ctx, client, cfg, initialData)
		if err != nil {
			return nil, errors.Join(errGetCommunityPost, err)
		}
		post.CommentCount = count
		post.Comments = comments
	}
	return post, nil
}

func (c *CommunityPost) Get(writer io.Writer) error {
	c.ensureFields()
	post, err := c.Fetch()
	if err != nil {
		return err
	}

	switch c.Output {
	case "json":
		utils.PrintJSON(post, writer)
	case "yaml":
		utils.PrintYAML(post, writer)
	default:
		tb := table.NewWriter()
		defer tb.Render()
		tb.SetOutputMirror(writer)
		tb.SetStyle(pkg.TableStyle)
		tb.AppendHeader(table.Row{"ID", "Author", "Published", "Text"})
		tb.AppendRow(table.Row{post.ID, post.Author, post.PublishedText, post.Text})
	}
	return nil
}

func (c *CommunityPost) ensureFields() {
	if c.Fields == nil {
		c.Fields = &common.Fields{}
	}
}

func (c *CommunityPost) resolveURL() (string, string, error) {
	postID := strings.TrimSpace(c.PostID)
	rawURL := strings.TrimSpace(c.URL)

	if rawURL != "" {
		parsed, err := url.Parse(rawURL)
		if err != nil {
			return "", "", errors.Join(errGetCommunityPost, err)
		}
		parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
		for i, part := range parts {
			if part == "post" && i+1 < len(parts) {
				postID = parts[i+1]
				break
			}
		}
		parsed.RawQuery = ""
		parsed.Fragment = ""
		return parsed.String(), postID, nil
	}

	if postID == "" {
		return "", "", errMissingPostLocator
	}

	base := strings.TrimRight(c.WebBaseURL, "/")
	if base == "" {
		base = defaultWebBaseURL
	}
	return base + "/post/" + url.PathEscape(postID), postID, nil
}

func extractInitialData(html string) (any, error) {
	markers := []string{"var ytInitialData =", "window[\"ytInitialData\"] =", "ytInitialData ="}
	for _, marker := range markers {
		idx := strings.Index(html, marker)
		if idx < 0 {
			continue
		}
		start := strings.Index(html[idx:], "{")
		if start < 0 {
			continue
		}
		start += idx
		end, ok := scanJSONEnd(html, start)
		if !ok {
			continue
		}
		var data any
		if err := json.Unmarshal([]byte(html[start:end]), &data); err != nil {
			return nil, err
		}
		return data, nil
	}
	return nil, errMissingInitialData
}

func extractWebConfig(html string) (map[string]any, error) {
	apiKeyIdx := strings.Index(html, "INNERTUBE_API_KEY")
	if apiKeyIdx < 0 {
		return nil, errMissingWebConfig
	}
	setIdx := strings.LastIndex(html[:apiKeyIdx], "ytcfg.set(")
	if setIdx < 0 {
		return nil, errMissingWebConfig
	}
	start := strings.Index(html[setIdx:], "{")
	if start < 0 {
		return nil, errMissingWebConfig
	}
	start += setIdx
	end, ok := scanJSONEnd(html, start)
	if !ok {
		return nil, errMissingWebConfig
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(html[start:end]), &cfg); err != nil {
		return nil, err
	}
	if stringValue(cfg["INNERTUBE_API_KEY"]) == "" {
		return nil, errMissingWebConfig
	}
	if _, ok := asMap(cfg["INNERTUBE_CONTEXT"]); !ok {
		return nil, errMissingWebConfig
	}
	return cfg, nil
}

func (c *CommunityPost) fetchComments(ctx context.Context, client *http.Client, cfg map[string]any, initialData any) ([]Comment, string, error) {
	token := firstContinuationToken(initialData)
	if token == "" {
		return nil, "", nil
	}

	var comments []Comment
	var commentCount string
	maxResults := c.MaxResults
	if maxResults <= 0 {
		maxResults = 20
	}

	for token != "" && int64(len(comments)) < maxResults {
		res, err := c.fetchContinuation(ctx, client, cfg, token)
		if err != nil {
			return nil, commentCount, err
		}
		if commentCount == "" {
			commentCount = parseCommentCount(res)
		}

		pageComments := commentsFromResponse(res)
		for i := range pageComments {
			if int64(len(comments)) >= maxResults {
				break
			}
			if c.IncludeReplies {
				replies, err := c.fetchReplies(ctx, client, cfg, res, pageComments[i].ID)
				if err != nil {
					return nil, commentCount, err
				}
				pageComments[i].Replies = replies
			}
			comments = append(comments, pageComments[i])
		}
		token = nextContinuationTokenForTarget(res, "comments-section")
	}
	return comments, commentCount, nil
}

func (c *CommunityPost) fetchReplies(ctx context.Context, client *http.Client, cfg map[string]any, topLevelResponse map[string]any, commentID string) ([]Comment, error) {
	token := replyContinuationToken(topLevelResponse, commentID)
	if token == "" {
		return nil, nil
	}

	var replies []Comment
	maxReplies := c.MaxReplies
	if maxReplies <= 0 {
		maxReplies = 20
	}

	for token != "" && int64(len(replies)) < maxReplies {
		res, err := c.fetchContinuation(ctx, client, cfg, token)
		if err != nil {
			return nil, err
		}
		pageReplies := commentsFromResponse(res)
		for _, reply := range pageReplies {
			if int64(len(replies)) >= maxReplies {
				break
			}
			if reply.ParentID == "" {
				reply.ParentID = commentID
			}
			replies = append(replies, reply)
		}
		token = nextReplyContinuationToken(res)
	}
	return replies, nil
}

func (c *CommunityPost) fetchContinuation(ctx context.Context, client *http.Client, cfg map[string]any, token string) (map[string]any, error) {
	base := strings.TrimRight(c.WebBaseURL, "/")
	if base == "" {
		base = defaultWebBaseURL
	}
	apiURL := base + "/youtubei/v1/browse?key=" + url.QueryEscape(stringValue(cfg["INNERTUBE_API_KEY"]))
	body := map[string]any{
		"context":      cfg["INNERTUBE_CONTEXT"],
		"continuation": token,
	}
	rawBody, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(rawBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; yutu/1.0)")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("unexpected continuation status %s", res.Status)
	}
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func scanJSONEnd(s string, start int) (int, bool) {
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		ch := s[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch ch {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1, true
			}
		}
	}
	return 0, false
}

func findPostRenderer(v any, postID string) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		if renderer, ok := asMap(x["backstagePostRenderer"]); ok && matchesPostID(renderer, postID) {
			return renderer
		}
		if matchesPostID(x, postID) && (x["contentText"] != nil || x["authorText"] != nil) {
			return x
		}
		for _, child := range x {
			if renderer := findPostRenderer(child, postID); renderer != nil {
				return renderer
			}
		}
	case []any:
		for _, child := range x {
			if renderer := findPostRenderer(child, postID); renderer != nil {
				return renderer
			}
		}
	}
	return nil
}

func matchesPostID(renderer map[string]any, postID string) bool {
	if postID == "" {
		return true
	}
	return stringValue(renderer["postId"]) == postID
}

func parsePostRenderer(renderer map[string]any) *Post {
	post := &Post{
		ID:            stringValue(renderer["postId"]),
		Author:        textValue(renderer["authorText"]),
		PublishedText: textValue(renderer["publishedTimeText"]),
		Text:          textValue(renderer["contentText"]),
		VoteCount:     textValue(renderer["voteCount"]),
		ReplyCount:    firstTextByKey(renderer, "replyCount"),
	}

	if endpoint, ok := asMap(renderer["authorEndpoint"]); ok {
		post.AuthorChannelID = firstStringByKey(endpoint, "browseId")
	}

	if attachment, ok := asMap(renderer["backstageAttachment"]); ok {
		post.Images = collectImages(attachment)
		post.Videos = collectVideos(attachment)
		post.Polls = collectPolls(attachment)
	}
	return post
}

func firstContinuationToken(v any) string {
	var token string
	walk(v, func(m map[string]any) {
		if token != "" {
			return
		}
		if renderer, ok := asMap(m["continuationItemRenderer"]); ok {
			token = continuationToken(renderer)
		}
	})
	return token
}

func nextContinuationTokenForTarget(v any, targetID string) string {
	for _, cmdName := range []string{
		"reloadContinuationItemsCommand",
		"appendContinuationItemsAction",
		"appendContinuationItemsCommand",
	} {
		if token := continuationTokenForCommand(v, cmdName, targetID); token != "" {
			return token
		}
	}
	return ""
}

func continuationTokenForCommand(v any, cmdName string, targetID string) string {
	var token string
	walk(v, func(m map[string]any) {
		if token != "" {
			return
		}
		cmd, ok := asMap(m[cmdName])
		if !ok || stringValue(cmd["targetId"]) != targetID {
			return
		}
		items, _ := cmd["continuationItems"].([]any)
		for _, item := range items {
			itemMap, ok := asMap(item)
			if !ok {
				continue
			}
			if renderer, ok := asMap(itemMap["continuationItemRenderer"]); ok {
				token = continuationToken(renderer)
				return
			}
		}
	})
	return token
}

func nextReplyContinuationToken(v any) string {
	var token string
	walk(v, func(m map[string]any) {
		if token != "" {
			return
		}
		for _, cmdName := range []string{
			"reloadContinuationItemsCommand",
			"appendContinuationItemsAction",
			"appendContinuationItemsCommand",
		} {
			cmd, ok := asMap(m[cmdName])
			if !ok || !strings.HasPrefix(stringValue(cmd["targetId"]), "comment-replies-item-") {
				continue
			}
			items, _ := cmd["continuationItems"].([]any)
			for _, item := range items {
				itemMap, ok := asMap(item)
				if !ok {
					continue
				}
				if renderer, ok := asMap(itemMap["continuationItemRenderer"]); ok {
					token = continuationToken(renderer)
					return
				}
			}
		}
	})
	return token
}

func replyContinuationToken(v any, commentID string) string {
	var token string
	walk(v, func(m map[string]any) {
		if token != "" {
			return
		}
		thread, ok := asMap(m["commentThreadRenderer"])
		if !ok {
			return
		}
		if commentIDFromThread(thread) != commentID {
			return
		}
		if replies, ok := asMap(thread["replies"]); ok {
			walk(replies, func(replyMap map[string]any) {
				if token != "" {
					return
				}
				if renderer, ok := asMap(replyMap["continuationItemRenderer"]); ok {
					token = continuationToken(renderer)
				}
			})
		}
	})
	return token
}

func commentsFromResponse(res map[string]any) []Comment {
	entities := commentEntities(res)
	keys := orderedCommentKeys(res)
	out := make([]Comment, 0, len(keys))
	for _, key := range keys {
		entity := entities[key]
		if entity == nil {
			continue
		}
		comment := parseCommentEntity(entity)
		if comment.ID != "" || comment.Text != "" {
			out = append(out, comment)
		}
	}
	return out
}

func commentEntities(v any) map[string]map[string]any {
	entities := map[string]map[string]any{}
	walk(v, func(m map[string]any) {
		payload, ok := asMap(m["payload"])
		if !ok {
			return
		}
		entity, ok := asMap(payload["commentEntityPayload"])
		if !ok {
			return
		}
		key := stringValue(entity["key"])
		if key != "" {
			entities[key] = entity
		}
	})
	return entities
}

func orderedCommentKeys(v any) []string {
	var keys []string
	walk(v, func(m map[string]any) {
		thread, ok := asMap(m["commentThreadRenderer"])
		if !ok {
			return
		}
		if key := commentKeyFromThread(thread); key != "" {
			keys = append(keys, key)
		}
	})
	return keys
}

func parseCommentEntity(entity map[string]any) Comment {
	properties, _ := asMap(entity["properties"])
	author, _ := asMap(entity["author"])
	toolbar, _ := asMap(entity["toolbar"])
	content, _ := asMap(properties["content"])

	comment := Comment{
		ID:              stringValue(properties["commentId"]),
		Author:          stringValue(author["displayName"]),
		AuthorChannelID: stringValue(author["channelId"]),
		Text:            stringValue(content["content"]),
		PublishedText:   stringValue(properties["publishedTime"]),
		LikeCount:       strings.TrimSpace(stringValue(toolbar["likeCountNotliked"])),
		ReplyCount:      strings.TrimSpace(stringValue(toolbar["replyCount"])),
		ReplyLevel:      intValue(properties["replyLevel"]),
	}
	if comment.ReplyCount == "" {
		comment.ReplyCount = replyCountFromA11y(stringValue(toolbar["replyCountA11y"]))
	}
	if comment.ReplyLevel > 0 {
		comment.ParentID = parentCommentID(comment.ID)
	}
	return comment
}

func parseCommentCount(v any) string {
	var count string
	walk(v, func(m map[string]any) {
		if count != "" {
			return
		}
		renderer, ok := asMap(m["commentsHeaderRenderer"])
		if !ok {
			return
		}
		count = textValue(renderer["commentsCount"])
		if count == "" {
			count = textValue(renderer["countText"])
		}
	})
	return count
}

func continuationToken(renderer map[string]any) string {
	endpoint, ok := asMap(renderer["continuationEndpoint"])
	if !ok {
		return ""
	}
	command, ok := asMap(endpoint["continuationCommand"])
	if !ok {
		return ""
	}
	return stringValue(command["token"])
}

func commentKeyFromThread(thread map[string]any) string {
	viewModel, ok := asMap(thread["commentViewModel"])
	if !ok {
		return ""
	}
	inner, ok := asMap(viewModel["commentViewModel"])
	if !ok {
		return ""
	}
	return stringValue(inner["commentKey"])
}

func commentIDFromThread(thread map[string]any) string {
	viewModel, ok := asMap(thread["commentViewModel"])
	if !ok {
		return ""
	}
	inner, ok := asMap(viewModel["commentViewModel"])
	if !ok {
		return ""
	}
	return stringValue(inner["commentId"])
}

func parentCommentID(commentID string) string {
	if idx := strings.LastIndex(commentID, "."); idx > 0 {
		return commentID[:idx]
	}
	return ""
}

func replyCountFromA11y(s string) string {
	if s == "" {
		return ""
	}
	return strings.Fields(s)[0]
}

func textValue(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case map[string]any:
		if s := stringValue(x["simpleText"]); s != "" {
			return s
		}
		if runs, ok := x["runs"].([]any); ok {
			var b strings.Builder
			for _, run := range runs {
				if m, ok := asMap(run); ok {
					b.WriteString(stringValue(m["text"]))
				}
			}
			return b.String()
		}
	}
	return ""
}

func collectImages(v any) []Image {
	var images []Image
	seen := map[string]struct{}{}
	walk(v, func(m map[string]any) {
		if image, ok := asMap(m["image"]); ok {
			for _, thumb := range thumbnails(image) {
				if _, exists := seen[thumb.URL]; thumb.URL != "" && !exists {
					seen[thumb.URL] = struct{}{}
					images = append(images, thumb)
				}
			}
		}
	})
	return images
}

func collectVideos(v any) []Video {
	var videos []Video
	seen := map[string]struct{}{}
	walk(v, func(m map[string]any) {
		videoID := stringValue(m["videoId"])
		if videoID == "" {
			return
		}
		if _, exists := seen[videoID]; exists {
			return
		}
		seen[videoID] = struct{}{}
		video := Video{ID: videoID, Title: textValue(m["title"])}
		if thumbnail, ok := asMap(m["thumbnail"]); ok {
			thumbs := thumbnails(thumbnail)
			if len(thumbs) > 0 {
				video.Thumbnail = thumbs[len(thumbs)-1].URL
			}
		}
		videos = append(videos, video)
	})
	return videos
}

func collectPolls(v any) []Poll {
	var polls []Poll
	walk(v, func(m map[string]any) {
		if choices, ok := m["choices"].([]any); ok {
			poll := Poll{}
			for _, choice := range choices {
				if cm, ok := asMap(choice); ok {
					if text := textValue(cm["text"]); text != "" {
						poll.Choices = append(poll.Choices, text)
					}
				}
			}
			if len(poll.Choices) > 0 {
				polls = append(polls, poll)
			}
		}
	})
	return polls
}

func thumbnails(m map[string]any) []Image {
	raw, ok := m["thumbnails"].([]any)
	if !ok {
		return nil
	}
	out := make([]Image, 0, len(raw))
	for _, item := range raw {
		thumb, ok := asMap(item)
		if !ok {
			continue
		}
		out = append(out, Image{
			URL:    stringValue(thumb["url"]),
			Width:  intValue(thumb["width"]),
			Height: intValue(thumb["height"]),
		})
	}
	return out
}

func firstTextByKey(v any, key string) string {
	var found string
	walk(v, func(m map[string]any) {
		if found != "" {
			return
		}
		if val, ok := m[key]; ok {
			found = textValue(val)
		}
	})
	return found
}

func firstStringByKey(v any, key string) string {
	var found string
	walk(v, func(m map[string]any) {
		if found != "" {
			return
		}
		if val, ok := m[key]; ok {
			found = stringValue(val)
		}
	})
	return found
}

func walk(v any, fn func(map[string]any)) {
	switch x := v.(type) {
	case map[string]any:
		fn(x)
		for _, child := range x {
			walk(child, fn)
		}
	case []any:
		for _, child := range x {
			walk(child, fn)
		}
	}
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func intValue(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	default:
		return 0
	}
}

func WithURL(rawURL string) Option {
	return func(c *CommunityPost) {
		c.URL = rawURL
	}
}

func WithPostID(postID string) Option {
	return func(c *CommunityPost) {
		c.PostID = postID
	}
}

func WithOutput(output string) Option {
	return func(c *CommunityPost) {
		c.Output = output
	}
}

func WithMaxResults(maxResults int64) Option {
	return common.WithMaxResults[*CommunityPost](maxResults)
}

func WithIncludeComments(include bool) Option {
	return func(c *CommunityPost) {
		c.IncludeComments = include
	}
}

func WithIncludeReplies(include bool) Option {
	return func(c *CommunityPost) {
		c.IncludeReplies = include
	}
}

func WithMaxReplies(maxReplies int64) Option {
	return func(c *CommunityPost) {
		if maxReplies < 0 {
			c.MaxReplies = 1
		} else if maxReplies == 0 {
			c.MaxReplies = 20
		} else {
			c.MaxReplies = maxReplies
		}
	}
}

func WithHTTPClient(client *http.Client) Option {
	return func(c *CommunityPost) {
		c.HTTPClient = client
	}
}

func WithWebBaseURL(baseURL string) Option {
	return func(c *CommunityPost) {
		c.WebBaseURL = baseURL
	}
}

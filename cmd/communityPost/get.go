// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package communityPost

import (
	"encoding/json"
	"io"

	cobramcp "github.com/eat-pray-ai/cobra-mcp"
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/communityPost"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

const (
	getTool    = "communityPost-get"
	getShort   = "Get a community post"
	getLong    = "Get a YouTube community post from a public youtube.com/post URL. This uses YouTube web page data, not the official YouTube Data API."
	getExample = `# Get a community post by URL
yutu communityPost get --url "https://youtube.com/post/Ugkx..."
# Get a community post with top-level comments and replies
yutu communityPost get --url "https://youtube.com/post/Ugkx..." --includeComments --includeReplies --maxResults 50 --maxReplies 20 --output json
# Get a community post by post ID
yutu communityPost get --postId Ugkx... --output json`
)

var getInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{},
	Properties: map[string]*jsonschema.Schema{
		"url":     {Type: "string", Description: urlUsage},
		"post_id": {Type: "string", Description: postIDUsage},
		"include_comments": {
			Type: "boolean", Description: "Fetch top-level community post comments", Default: json.RawMessage(`false`),
		},
		"include_replies": {
			Type: "boolean", Description: "Fetch replies for returned top-level comments", Default: json.RawMessage(`false`),
		},
		"max_results": {
			Type: "number", Description: pkg.MRUsage, Default: json.RawMessage(`20`),
		},
		"max_replies": {
			Type: "number", Description: "Maximum replies to fetch per top-level comment", Default: json.RawMessage(`20`),
		},
		"output": {
			Type: "string", Enum: []any{"json", "yaml", "table"},
			Description: pkg.TableUsage, Default: json.RawMessage(`"yaml"`),
		},
	},
}

func init() {
	mcp.AddTool(
		cmd.Server, &mcp.Tool{
			Name: getTool, Title: getShort, Description: getLong,
			InputSchema: getInSchema, Annotations: &mcp.ToolAnnotations{
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(true),
				ReadOnlyHint:    true,
			},
		}, cobramcp.GenToolHandler(
			getTool, func(input communityPost.CommunityPost, writer io.Writer) error {
				return input.Get(writer)
			},
		),
	)
	communityPostCmd.AddCommand(getCmd)

	getCmd.Flags().StringVarP(&rawURL, "url", "u", "", urlUsage)
	getCmd.Flags().StringVarP(&postID, "postId", "i", "", postIDUsage)
	getCmd.Flags().BoolVarP(&includeComments, "includeComments", "c", false, "Fetch top-level community post comments")
	getCmd.Flags().BoolVarP(&includeReplies, "includeReplies", "r", false, "Fetch replies for returned top-level comments")
	getCmd.Flags().Int64VarP(&maxResults, "maxResults", "n", 20, pkg.MRUsage)
	getCmd.Flags().Int64Var(&maxReplies, "maxReplies", 20, "Maximum replies to fetch per top-level comment")
	getCmd.Flags().StringP("output", "o", "table", pkg.TableUsage)
}

var getCmd = &cobra.Command{
	Use:     "get",
	Short:   getShort,
	Long:    getLong,
	Example: getExample,
	Run: func(cmd *cobra.Command, args []string) {
		output, _ := cmd.Flags().GetString("output")
		input := communityPost.NewCommunityPost(
			communityPost.WithURL(rawURL),
			communityPost.WithPostID(postID),
			communityPost.WithIncludeComments(includeComments),
			communityPost.WithIncludeReplies(includeReplies),
			communityPost.WithMaxResults(maxResults),
			communityPost.WithMaxReplies(maxReplies),
			communityPost.WithOutput(output),
		)
		utils.HandleCmdError(input.Get(cmd.OutOrStdout()), cmd)
	},
}

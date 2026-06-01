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
# Get a community post by post ID
yutu communityPost get --postId Ugkx... --output json`
)

var getInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{},
	Properties: map[string]*jsonschema.Schema{
		"url":     {Type: "string", Description: urlUsage},
		"post_id": {Type: "string", Description: postIDUsage},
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
			communityPost.WithOutput(output),
		)
		utils.HandleCmdError(input.Get(cmd.OutOrStdout()), cmd)
	},
}

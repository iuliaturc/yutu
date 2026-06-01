// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package communityPost

import (
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/spf13/cobra"
)

const (
	short       = "Fetch YouTube community posts and replies"
	long        = "Fetch YouTube community posts and optional comments/replies from public YouTube web pages."
	urlUsage    = "YouTube community post URL"
	postIDUsage = "YouTube community post ID"
)

var (
	rawURL          string
	postID          string
	includeComments bool
	includeReplies  bool
	maxResults      int64
	maxReplies      int64
)

var communityPostCmd = &cobra.Command{
	Use:   "communityPost",
	Short: short,
	Long:  long,
	Run: func(cmd *cobra.Command, args []string) {
		_ = cmd.Help()
	},
}

func init() {
	cmd.RootCmd.AddCommand(communityPostCmd)
}

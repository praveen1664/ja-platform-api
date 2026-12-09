package github

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/go-github/v79/github"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
)

// GetFile retrieves the content of a file from the repository.
func (c *Client) GetFile(ctx context.Context, owner, repo, path, ref string) (content, sha string, err error) {
	opts := &github.RepositoryContentGetOptions{Ref: ref}
	fileContent, _, _, err := c.client.Repositories.GetContents(ctx, owner, repo, path, opts)
	if err != nil {
		return "", "", fmt.Errorf("failed to get file content: %w", err)
	}

	if fileContent == nil {
		return "", "", errors.New("file not found or is a directory")
	}

	content, err = fileContent.GetContent()
	if err != nil {
		return "", "", fmt.Errorf("failed to decode file content: %w", err)
	}

	return content, fileContent.GetSHA(), nil
}

// FileInfo contains information about a file in a repository.
type FileInfo struct {
	Path    string
	Content string
	SHA     string
	Type    string // "file" or "dir"
}

// ListDirectoryFiles lists all files (recursively) in a directory.
func (c *Client) ListDirectoryFiles(ctx context.Context, owner, repo, path, ref string) ([]FileInfo, error) {
	var files []FileInfo

	// Get directory contents
	_, directoryContent, _, err := c.client.Repositories.GetContents(ctx, owner, repo, path, &github.RepositoryContentGetOptions{Ref: ref})
	if err != nil {
		return nil, fmt.Errorf("failed to get directory contents: %w", err)
	}

	// Process each item
	for _, item := range directoryContent {
		if item.GetType() == "file" {
			// Get file content
			content, sha, err := c.GetFile(ctx, owner, repo, item.GetPath(), ref)
			if err != nil {
				return nil, fmt.Errorf("failed to get file %s: %w", item.GetPath(), err)
			}

			files = append(files, FileInfo{
				Path:    item.GetPath(),
				Content: content,
				SHA:     sha,
				Type:    "file",
			})
		} else if item.GetType() == "dir" {
			// Recursively process subdirectories
			subFiles, err := c.ListDirectoryFiles(ctx, owner, repo, item.GetPath(), ref)
			if err != nil {
				return nil, fmt.Errorf("failed to list subdirectory %s: %w", item.GetPath(), err)
			}
			files = append(files, subFiles...)
		}
	}

	return files, nil
}

// ListDirectories lists only directories (non-recursive) in a given path.
func (c *Client) ListDirectories(ctx context.Context, owner, repo, path, ref string) ([]string, error) {
	// Get directory contents
	_, directoryContent, _, err := c.client.Repositories.GetContents(ctx, owner, repo, path, &github.RepositoryContentGetOptions{Ref: ref})
	if err != nil {
		return nil, fmt.Errorf("failed to get directory contents: %w", err)
	}

	var directories []string
	for _, item := range directoryContent {
		if item.GetType() == "dir" {
			directories = append(directories, item.GetName())
		}
	}

	return directories, nil
}

// UpdateFile updates an existing file in the repository.
func (c *Client) UpdateFile(ctx context.Context, owner, repo, path, content, sha, message, branch string) error {
	// Require authenticated user for commit attribution
	user := authctx.FromContext(ctx)
	if user == nil {
		return errors.New("commit author required: no authenticated user in context")
	}

	opts := &github.RepositoryContentFileOptions{
		Message: github.Ptr(withCoAuthor(message, user)),
		Content: []byte(content),
		SHA:     github.Ptr(sha),
		Branch:  github.Ptr(branch),
	}

	_, _, err := c.client.Repositories.UpdateFile(ctx, owner, repo, path, opts)
	if err != nil {
		return fmt.Errorf("failed to update file: %w", err)
	}

	return nil
}

// CreateFile creates a new file in the repository (file must not already exist).
func (c *Client) CreateFile(ctx context.Context, owner, repo, path, content, message, branch string) error {
	// Require authenticated user for commit attribution
	user := authctx.FromContext(ctx)
	if user == nil {
		return errors.New("commit author required: no authenticated user in context")
	}

	opts := &github.RepositoryContentFileOptions{
		Message: github.Ptr(withCoAuthor(message, user)),
		Content: []byte(content),
		Branch:  github.Ptr(branch),
	}

	_, _, err := c.client.Repositories.CreateFile(ctx, owner, repo, path, opts)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}

	return nil
}

// DeleteFile deletes a file from the repository.
func (c *Client) DeleteFile(ctx context.Context, owner, repo, path, sha, message, branch string) error {
	user := authctx.FromContext(ctx)
	if user == nil {
		return errors.New("commit author required: no authenticated user in context")
	}

	opts := &github.RepositoryContentFileOptions{
		Message: github.Ptr(withCoAuthor(message, user)),
		SHA:     github.Ptr(sha),
		Branch:  github.Ptr(branch),
	}

	_, _, err := c.client.Repositories.DeleteFile(ctx, owner, repo, path, opts)
	if err != nil {
		return fmt.Errorf("failed to delete file: %w", err)
	}

	return nil
}

// NewFileEntry represents a file to be created in a single commit via the Git Trees API.
type NewFileEntry struct {
	Path    string
	Content string
}

// CreateFilesAsCommit creates multiple files in a single commit using the Git Trees API.
// This is significantly faster than creating files one-by-one via the Contents API
// because it requires only 3 API calls regardless of how many files are being created:
//  1. Get the current branch ref
//  2. Create a tree with all files
//  3. Create a commit and update the ref
func (c *Client) CreateFilesAsCommit(ctx context.Context, owner, repo, branch, message string, files []NewFileEntry) error {
	// Require authenticated user for commit attribution
	user := authctx.FromContext(ctx)
	if user == nil {
		return errors.New("commit author required: no authenticated user in context")
	}

	// 1. Get the current branch HEAD ref
	ref, _, err := c.client.Git.GetRef(ctx, owner, repo, "refs/heads/"+branch)
	if err != nil {
		return fmt.Errorf("failed to get branch ref: %w", err)
	}
	baseSHA := ref.GetObject().GetSHA()

	// 2. Build tree entries with inline content (no need to create blobs separately)
	treeEntries := make([]*github.TreeEntry, 0, len(files))
	for _, f := range files {
		treeEntries = append(treeEntries, &github.TreeEntry{
			Path:    github.Ptr(f.Path),
			Mode:    github.Ptr("100644"), // regular file
			Type:    github.Ptr("blob"),
			Content: github.Ptr(f.Content),
		})
	}

	tree, _, err := c.client.Git.CreateTree(ctx, owner, repo, baseSHA, treeEntries)
	if err != nil {
		return fmt.Errorf("failed to create tree: %w", err)
	}

	// 3. Create commit pointing to the new tree
	commit, _, err := c.client.Git.CreateCommit(ctx, owner, repo, github.Commit{
		Message: github.Ptr(withCoAuthor(message, user)),
		Tree:    tree,
		Parents: []*github.Commit{{SHA: github.Ptr(baseSHA)}},
	}, nil)
	if err != nil {
		return fmt.Errorf("failed to create commit: %w", err)
	}

	// 4. Update the branch ref to point to the new commit
	_, _, err = c.client.Git.UpdateRef(ctx, owner, repo, "refs/heads/"+branch, github.UpdateRef{
		SHA: commit.GetSHA(),
	})
	if err != nil {
		return fmt.Errorf("failed to update branch ref: %w", err)
	}

	return nil
}

// TreeEntry represents an entry in a Git tree (from GitHub API).
type TreeEntry struct {
	Path string
	Type string // "blob" for file, "tree" for directory
	SHA  string
	Size int
	Mode string
}

// GetTree retrieves the full Git tree for a repository at a specific ref (branch/commit)
// This is more efficient than recursive directory listing for large repositories.
func (c *Client) GetTree(ctx context.Context, owner, repo, ref string, recursive bool) ([]TreeEntry, error) {
	// Get the commit for the ref
	commit, _, err := c.client.Repositories.GetCommit(ctx, owner, repo, ref, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get commit for ref %s: %w", ref, err)
	}

	treeSHA := commit.GetCommit().GetTree().GetSHA()

	// Get the tree
	tree, _, err := c.client.Git.GetTree(ctx, owner, repo, treeSHA, recursive)
	if err != nil {
		return nil, fmt.Errorf("failed to get tree: %w", err)
	}

	// Convert to our TreeEntry format
	entries := make([]TreeEntry, 0, len(tree.Entries))
	for _, entry := range tree.Entries {
		entries = append(entries, TreeEntry{
			Path: entry.GetPath(),
			Type: entry.GetType(),
			SHA:  entry.GetSHA(),
			Size: entry.GetSize(),
			Mode: entry.GetMode(),
		})
	}

	return entries, nil
}

// withCoAuthor appends a Co-authored-by trailer to the commit message.
// GitHub recognizes this trailer and displays the user as a co-author,
// while the App remains the primary author/committer with a verified signature.
func withCoAuthor(message string, user *authctx.User) string {
	return fmt.Sprintf("%s\n\nCo-authored-by: %s <%s>", message, user.Name, user.Email)
}

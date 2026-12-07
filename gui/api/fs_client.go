package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

func (c *Client) postFS(path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	resp, err := c.send(http.MethodPost, path, body, RequestTimeout)
	if err != nil {
		return fmt.Errorf("the backup service could not be reached: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("could not read the service's reply: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return restoreError(raw, resp.StatusCode)
	}
	return json.Unmarshal(raw, out)
}

// FSDrives lists the machine's drives.
func (c *Client) FSDrives() ([]DriveInfo, error) {
	var out FSListResponse
	if err := c.postFS("/fs/list", FSListRequest{Drives: true}, &out); err != nil {
		return nil, err
	}
	return out.Drives, nil
}

// FSList lists the folders under path as this caller; "" is their default.
func (c *Client) FSList(path string) (*FolderListing, error) {
	var out FSListResponse
	if err := c.postFS("/fs/list", FSListRequest{Path: path}, &out); err != nil {
		return nil, err
	}
	if out.Listing == nil {
		return nil, fmt.Errorf("the service answered a folder listing with nothing")
	}
	return out.Listing, nil
}

// FSMkdir creates a folder inside parent as this caller.
func (c *Client) FSMkdir(parent, name string) (string, error) {
	var out FSMkdirResponse
	if err := c.postFS("/fs/mkdir", FSMkdirRequest{Parent: parent, Name: name}, &out); err != nil {
		return "", err
	}
	return out.Path, nil
}

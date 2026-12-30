package dockercli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/moby/moby/client"
	"github.com/moby/moby/client/pkg/versions"
)

// ImageStreamer moves whole images in and out of the host's image store.
type ImageStreamer interface {
	BuiltHere(ctx context.Context, id string) (bool, error)
	ImageSave(ctx context.Context, id string) (io.ReadCloser, error)
	ImageLoad(ctx context.Context, archive io.Reader) (string, error)
}

var _ ImageStreamer = (*Client)(nil)

// BuiltHere reports whether no registry is known to have the image id, so a
// pull cannot bring it back.
func (c *Client) BuiltHere(ctx context.Context, id string) (bool, error) {
	img, err := c.api.ImageInspect(ctx, id)
	if err != nil {
		return false, fmt.Errorf("dockercli: image inspect: %w", err)
	}
	if img.Descriptor == nil {
		return len(img.RepoDigests) == 0, nil
	}
	// The containerd store gives built images a repo digest as well, and names
	// the registry an image came from only since API 1.53. An older daemon
	// cannot tell the two apart, and every image would count as built.
	if versions.LessThan(c.api.ClientVersion(), "1.53") {
		return false, nil
	}
	return img.Identity == nil || len(img.Identity.Pull) == 0, nil
}

// ImageSave streams the image id as docker save writes it. The daemon reports
// an error after the first byte inside the stream, so the caller has to check
// that the archive is whole.
func (c *Client) ImageSave(ctx context.Context, id string) (io.ReadCloser, error) {
	r, err := c.api.ImageSave(ctx, []string{id})
	if err != nil {
		return nil, fmt.Errorf("dockercli: image save: %w", err)
	}
	return r, nil
}

// ImageLoad loads an archive ImageSave wrote and returns the ID the image has
// here. That is another one than on the host it was saved on when the two
// daemons use different image stores.
func (c *Client) ImageLoad(ctx context.Context, archive io.Reader) (string, error) {
	res, err := c.api.ImageLoad(ctx, archive, client.ImageLoadWithQuiet(true))
	if err != nil {
		return "", fmt.Errorf("dockercli: image load: %w", err)
	}
	defer func() { _ = res.Close() }()
	ref, err := loadedRef(res)
	if err != nil {
		return "", fmt.Errorf("dockercli: image load: %w", err)
	}
	id, err := c.ImageID(ctx, ref)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", fmt.Errorf("dockercli: image load: the loaded image %s is not there", ref)
	}
	return id, nil
}

// loadedRef reads the name or ID of the loaded image from the daemon's answer.
func loadedRef(answer io.Reader) (string, error) {
	var ref string
	dec := json.NewDecoder(answer)
	for {
		var msg struct {
			Stream string `json:"stream"`
			Error  string `json:"error"`
		}
		if err := dec.Decode(&msg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return "", err
		}
		if msg.Error != "" {
			return "", errors.New(msg.Error)
		}
		for _, prefix := range []string{"Loaded image ID: ", "Loaded image: "} {
			if name, ok := strings.CutPrefix(msg.Stream, prefix); ok {
				ref = strings.TrimSpace(name)
			}
		}
	}
	if ref == "" {
		return "", errors.New("the daemon named no loaded image")
	}
	return ref, nil
}

package forms

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

const maxFolder = 500

// cleanFolder returns the path of an object folder without spare slashes and
// spaces. "" stays "" and means the standard folder. The root is no folder.
func cleanFolder(path string) (string, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", true
	}
	if !strings.HasPrefix(path, "/") || len(path) > maxFolder || strings.ContainsRune(path, '\\') || strings.ContainsFunc(path, unicode.IsControl) {
		return "", false
	}
	var out strings.Builder
	for part := range strings.SplitSeq(path, "/") {
		part = strings.TrimSpace(part)
		if part == "." || part == ".." || len(part) > 255 {
			return "", false
		}
		if part != "" {
			out.WriteString("/" + part)
		}
	}
	return out.String(), out.Len() > 0
}

// checkFolder tells whether the user may create objects in the folder.
// Submissions are written without a user, so this is the place to check it.
// A missing folder is created with the first submission.
func (f *Forms) checkFolder(ctx context.Context, access bundle.Access, path string) error {
	allowed, err := f.host.Can(ctx, access, bundle.KindObject, path, bundle.RightCreate)
	if err != nil {
		return err
	}
	if !allowed {
		return refuse(http.StatusUnprocessableEntity, "Choose a folder in which you may create objects.")
	}
	host, ok := f.host.(bundle.ObjectImportHost)
	if !ok {
		return errors.New("forms: the core version is too old")
	}
	// An object on the way cannot hold a folder, every submission would fail.
	for end := 1; end <= len(path); end++ {
		if end < len(path) && path[end] != '/' {
			continue
		}
		id, err := host.ObjectID(ctx, access, path[:end])
		if err != nil {
			return err
		}
		if id == 0 {
			break
		}
		// The host reports a folder as not found.
		object, err := f.host.GetObject(ctx, access, id)
		if err != nil && !errors.Is(err, bundle.ErrNotFound) && !errors.Is(err, bundle.ErrForbidden) {
			return err
		}
		if object != nil {
			return refuse(http.StatusUnprocessableEntity, "Choose a folder, not an object.")
		}
	}
	return nil
}

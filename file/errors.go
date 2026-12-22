package file

import "errors"

var ErrIsFile = errors.New("is already a file, not a dir")

// Package model defines the lossless clipboard payload shared by the platform
// adapter and the local store. Only display summaries go to the list view.
package model

type Content struct {
	Kind, Text, Source, OCR string
	Files                   []string
	PNG, HTML, RTF          []byte
}

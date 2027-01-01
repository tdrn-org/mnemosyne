/*
 * Copyright (c) 2026-2027 Holger de Carne
 * SPDX-License-Identifier: Apache-2.0
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package markdown

import (
	"bytes"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tdrn-org/mnemosyne/internal/crypto"
	"github.com/tdrn-org/mnemosyne/internal/domain"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

type Parser struct {
	md        goldmark.Markdown
	nature    Nature
	tokenizer Tokenizer
}

func NewParser(nature Nature, tokenizer Tokenizer) *Parser {
	p := &Parser{
		md:        goldmark.New(),
		nature:    nature,
		tokenizer: tokenizer,
	}
	return p
}

func (p *Parser) Parse(now time.Time, store, path string, source []byte, tokenLimit int) ([]domain.Chunk, error) {
	decoder := &chunkDecoder{
		now:           now,
		parser:        p,
		parserContext: parser.NewContext(),
		store:         store,
		path:          path,
		source:        source,
	}
	decoder.Decode()
	decoder.rootSection.computeTokenCount()
	return decoder.Chunk(tokenLimit), nil
}

type chunkDecoder struct {
	now            time.Time
	parser         *Parser
	parserContext  parser.Context
	store          string
	path           string
	source         []byte
	rootSection    *decodedSection
	currentSection *decodedSection
}

type decodedSection struct {
	Title       string
	HeadingPath headingPath
	Blocks      []*decodedBlock
	Children    []*decodedSection
	TokenCount  int
}

type decodedBlock struct {
	Content    string
	TokenCount int
}

func (d *chunkDecoder) Chunk(tokenLimit int) []domain.Chunk {
	aggregator := &chunkAggregator{
		decoder:     d,
		tokenLimit:  tokenLimit,
		chunks:      make([]domain.Chunk, 0),
		occurrences: make(map[string]int),
	}
	chunks := aggregator.Chunk(d.rootSection)
	return chunks
}

func (d *chunkDecoder) Decode() {
	d.rootSection = &decodedSection{
		HeadingPath: make(headingPath, 0),
		Blocks:      make([]*decodedBlock, 0),
		Children:    make([]*decodedSection, 0),
	}
	d.currentSection = d.rootSection
	reader := text.NewReader(d.source)
	rootNode := d.parser.md.Parser().Parse(reader, parser.WithContext(d.parserContext))
	ast.Walk(rootNode, d.walk)
}

func (d *chunkDecoder) walk(node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	switch node := node.(type) {
	case *ast.Heading:
		return d.walkHeading(node)
	case *ast.Paragraph:
		return d.walkParagraph(node)
	case *ast.TextBlock:
		return d.walkTextBlock(node)
	case *ast.List:
		return d.walkList(node)
	case *ast.FencedCodeBlock:
		return d.walkFCB(node)
	default:
		return d.walkDefault(node)
	}
}

func (d *chunkDecoder) walkDefault(node ast.Node) (ast.WalkStatus, error) {
	content := strings.TrimSpace(string(node.Lines().Value(d.source)))
	if content != "" {
		slog.Warn("ignoring non-empty node", slog.Any("kind", node.Kind()))
	}
	return ast.WalkContinue, nil
}

func (d *chunkDecoder) walkHeading(heading *ast.Heading) (ast.WalkStatus, error) {
	d.newSection(heading)
	return ast.WalkSkipChildren, nil
}

func (d *chunkDecoder) walkBaseBlock(baseBlock *ast.BaseBlock) (ast.WalkStatus, error) {
	content := strings.TrimSpace(string(baseBlock.Lines().Value(d.source)))
	tokenCount := d.parser.tokenizer.Count(content)
	d.currentSection.Blocks = append(d.currentSection.Blocks, &decodedBlock{
		Content:    content,
		TokenCount: tokenCount,
	})
	d.currentSection.TokenCount += tokenCount
	return ast.WalkSkipChildren, nil
}

func (d *chunkDecoder) walkParagraph(paragraph *ast.Paragraph) (ast.WalkStatus, error) {
	return d.walkBaseBlock(&paragraph.BaseBlock)
}

func (d *chunkDecoder) walkTextBlock(textBlock *ast.TextBlock) (ast.WalkStatus, error) {
	return d.walkBaseBlock(&textBlock.BaseBlock)
}

func (d *chunkDecoder) walkList(list *ast.List) (ast.WalkStatus, error) {
	return d.walkBaseBlock(&list.BaseBlock)
}

func (d *chunkDecoder) walkFCB(fcb *ast.FencedCodeBlock) (ast.WalkStatus, error) {
	if d.parser.nature.IsMetaFCB(fcb, d.source) {
		return ast.WalkSkipChildren, nil
	}
	return d.walkBaseBlock(&fcb.BaseBlock)
}

func (d *chunkDecoder) newSection(heading *ast.Heading) {
	title := strings.TrimSpace(string(heading.Lines().Value(d.source)))
	headingPath := append(headingPath{}, d.currentSection.HeadingPath...)
	headingPath = append(headingPath, d.currentSection.Title)
	headingPath.SetLevel(heading.Level - 1)
	d.currentSection = &decodedSection{
		Title:       title,
		HeadingPath: headingPath,
		Blocks:      make([]*decodedBlock, 0),
		Children:    make([]*decodedSection, 0),
	}
	d.rootSection.addChild(d.currentSection, 0)
}

func (s *decodedSection) addChild(child *decodedSection, level int) {
	if len(child.HeadingPath) == level {
		s.Children = append(s.Children, child)
		return
	}
	for _, next := range s.Children {
		if next.Title == child.HeadingPath[level] {
			next.addChild(child, level+1)
			return
		}
	}
	next := &decodedSection{
		HeadingPath: child.HeadingPath[:level],
		Blocks:      make([]*decodedBlock, 0),
		Children:    make([]*decodedSection, 0),
	}
	s.Children = append(s.Children, next)
	next.addChild(child, level+1)
}

// computeTokenCount sums the token counts of a section and all its descendants.
// It has to run once after decoding: a section is attached to its parent before
// its blocks are collected, so an increment on attach would only ever add zero.
func (s *decodedSection) computeTokenCount() int {
	total := 0
	for _, block := range s.Blocks {
		total += block.TokenCount
	}
	for _, child := range s.Children {
		total += child.computeTokenCount()
	}
	s.TokenCount = total
	return total
}

type chunkAggregator struct {
	decoder    *chunkDecoder
	tokenLimit int
	chunks     []domain.Chunk
	// occurrences counts how often a base id path has been used within this
	// document, so that sections sharing heading path and title still get
	// distinct chunk ids.
	occurrences map[string]int
}

func (a *chunkAggregator) Chunk(section *decodedSection) []domain.Chunk {
	a.chunkHelper(section)
	return a.chunks
}

func (a *chunkAggregator) chunkHelper(section *decodedSection) {
	if section.TokenCount < a.tokenLimit {
		a.addSectionFull(section)
	} else {
		a.addSectionShallow(section)
		for _, child := range section.Children {
			a.chunkHelper(child)
		}
	}
}

func (a *chunkAggregator) addSectionFull(section *decodedSection) {
	content := a.renderFull(section)
	if strings.TrimSpace(content) == "" {
		// A heading without any text below it (for example the last line of a
		// file) must not become an empty chunk.
		return
	}
	id := a.chunkID(section, 0)
	chunkHash := crypto.HashString(content)
	a.chunks = append(a.chunks, domain.Chunk{
		ID:            id,
		Store:         a.decoder.store,
		Path:          a.decoder.path,
		ChunkIndex:    int64(len(a.chunks)),
		ChunkHash:     chunkHash,
		LastSync:      domain.Timestamp(a.decoder.now),
		DocumentTitle: section.Title,
		HeadingPath:   section.HeadingPath,
		Tags:          make([]string, 0),
		Links:         make([]string, 0),
		Content:       content,
	})
}

func (a *chunkAggregator) renderFull(section *decodedSection) string {
	buffer := &strings.Builder{}
	for _, block := range section.Blocks {
		a.writeBlock(buffer, block)
	}
	for _, child := range section.Children {
		a.renderFullHelper(buffer, child)
	}
	return buffer.String()
}

func (a *chunkAggregator) renderFullHelper(buffer *strings.Builder, section *decodedSection) {
	buffer.WriteString(strings.Repeat("#", len(section.HeadingPath)+1))
	buffer.WriteString(section.Title)
	buffer.WriteRune('\n')
	for _, block := range section.Blocks {
		a.writeBlock(buffer, block)
	}
	for _, child := range section.Children {
		a.renderFullHelper(buffer, child)
	}
}

func (a *chunkAggregator) addSectionShallow(section *decodedSection) {
	content := a.renderShallow(section)
	if strings.TrimSpace(content) == "" {
		// A section that only holds child sections has no content of its own.
		// Emitting a chunk for it would store an empty embedding that can never
		// match anything, so it is skipped and its children are chunked instead.
		return
	}
	id := a.chunkID(section, 0)
	chunkHash := crypto.HashString(content)
	a.chunks = append(a.chunks, domain.Chunk{
		ID:            id,
		Store:         a.decoder.store,
		Path:          a.decoder.path,
		ChunkIndex:    int64(len(a.chunks)),
		ChunkHash:     chunkHash,
		LastSync:      domain.Timestamp(a.decoder.now),
		DocumentTitle: section.Title,
		HeadingPath:   section.HeadingPath,
		Tags:          make([]string, 0),
		Links:         make([]string, 0),
		Content:       content,
	})
}

func (a *chunkAggregator) renderShallow(section *decodedSection) string {
	buffer := &strings.Builder{}
	for _, block := range section.Blocks {
		a.writeBlock(buffer, block)
	}
	return buffer.String()
}

// chunkIDSeparator delimits the parts of a chunk id path. Without a separator the
// parts would run into each other and "heading path [X] with an empty title" would
// hash to the same id as "empty heading path with title X" - one of the two chunks
// would then silently overwrite the other in the store.
const chunkIDSeparator string = "\x00"

func (a *chunkAggregator) chunkID(section *decodedSection, subIndex int) string {
	idPath := bytes.Buffer{}
	idPath.WriteString(a.decoder.path)
	for _, heading := range section.HeadingPath {
		idPath.WriteString(chunkIDSeparator)
		idPath.WriteString(heading)
	}
	idPath.WriteString(chunkIDSeparator)
	idPath.WriteString(section.Title)
	idPath.WriteString(chunkIDSeparator)
	idPath.WriteString(strconv.Itoa(subIndex))
	// A heading level jump produces an intermediate section with an empty title, and
	// a document may repeat the very same heading. Those sections share heading path
	// and title, so the occurrence within the document disambiguates them.
	key := idPath.String()
	occurrence := a.occurrences[key]
	a.occurrences[key] = occurrence + 1
	idPath.WriteString(chunkIDSeparator)
	idPath.WriteString(strconv.Itoa(occurrence))
	return uuid.NewSHA1(uuid.NameSpaceURL, idPath.Bytes()).String()
}

func (a *chunkAggregator) writeBlock(buffer *strings.Builder, block *decodedBlock) {
	buffer.WriteString(strings.TrimSpace(block.Content))
	buffer.WriteString("\n\n")
}

type headingPath []string

func (p *headingPath) String() string {
	buffer := &strings.Builder{}
	for i, heading := range *p {
		if buffer.Len() > 0 {
			buffer.WriteString(" > ")
		}
		level := i + 1
		for range level {
			buffer.WriteRune('#')
		}
		buffer.WriteString(heading)
	}
	return buffer.String()
}

func (p *headingPath) SetLevel(level int) {
	if level < 0 {
		return
	}
	for len(*p) < level {
		*p = append(*p, "")
	}
	*p = (*p)[:level]
}

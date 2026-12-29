// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"hexone/httpclient"
	"hexone/ui/kit"
)

const (
	detailParams  = "params"
	detailHeaders = "headers"
	detailBody    = "body"
	detailAuth    = "auth"

	responsePretty  = "pretty"
	responseRaw     = "raw"
	responseHeaders = "headers"
)

var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

const maxTabs = 64

type requestRef struct {
	collection int
	folder     int
	request    int
}

type clientResult struct {
	response httpclient.Response
}

type View struct {
	path        string
	file        *httpclient.File
	loadIssue   error
	environment int
	selected    requestRef
	hasSelected bool
	openTabs    []requestRef
	activeTab   int
	strip       kit.Strip

	urlEd           widget.Editor
	queryEd         widget.Editor
	headersEd       widget.Editor
	bodyEd          widget.Editor
	responseEd      widget.Editor
	requestAuth     authEditorState
	environmentAuth authEditorState

	detailMode   string
	responseMode string
	method       string
	dirty        bool
	status       string

	collectionList       widget.List
	detailScrollbar      widget.Scrollbar
	responseScrollbar    widget.Scrollbar
	collectionSplit      splitHandle
	requestSplit         splitHandle
	collectionWidth      int
	requestRatio         float32
	requestExtent        float32
	requestSplitY        int
	requestSplitMinX     int
	requestSplitMaxX     int
	requestClicks        []widget.Clickable
	groupClicks          []widget.Clickable
	treeRenameEd         widget.Editor
	treeRenameActive     bool
	treeRenameFocus      bool
	treeRenameKind       string
	treeRenameRef        requestRef
	treeRenameOriginal   string
	detailAddClick       widget.Clickable
	addCollectionClick   widget.Clickable
	addRequestClick      widget.Clickable
	treeSelected         httpCollectionRow
	hasTreeSelected      bool
	treeKeyTag           byte
	keyboardTarget       httpKeyboardTarget
	collapsedCollections map[int]bool
	collapsedFolders     map[[2]int]bool
	methodClick          widget.Clickable
	envClick             widget.Clickable
	addEnvironmentClick  widget.Clickable
	methodMenuOpen       bool
	envMenuOpen          bool
	methodMenuClicks     []widget.Clickable
	envMenuClicks        []widget.Clickable
	envCycleOrigin       int
	envCyclePending      bool
	envCycleDue          time.Time
	envEditorOpen        bool
	envEditorIndex       int
	envEditorNameEd      widget.Editor
	envEditorVarsEd      widget.Editor
	envEditorScrollbar   widget.Scrollbar
	envEditorFocus       string
	envEditorAddClick    widget.Clickable
	envEditorSaveClick   widget.Clickable
	envEditorCancelClick widget.Clickable
	menuDismissTag       byte
	menuSurfaceTag       byte
	treeMenuOpen         bool
	treeMenuRow          httpCollectionRow
	treeMenuRowIndex     int
	treeMenuRenameClick  widget.Clickable
	treeMenuDeleteClick  widget.Clickable
	treeMenuRunClicks    []widget.Clickable
	sendClick            widget.Clickable
	saveClick            widget.Clickable
	detailClicks         [4]widget.Clickable
	responseClicks       [3]widget.Clickable
	hoverID              string
	hoverAnim            kit.Anim

	sending  bool
	cancel   context.CancelFunc
	resultCh chan clientResult
	sender   httpclient.Sender
	response httpclient.Response
	vault    *httpclient.Vault

	host       kit.Host
	invalidate func()
}

// New opens the collections at path. Secrets go through vault when there is one.
// invalidate is called from another goroutine when an answer has arrived.
func New(path string, vault *httpclient.Vault, invalidate func()) *View {
	st := &View{
		path:                 path,
		detailMode:           detailBody,
		responseMode:         responsePretty,
		resultCh:             make(chan clientResult, 1),
		sender:               httpclient.Send,
		vault:                vault,
		invalidate:           invalidate,
		requestRatio:         0.42,
		collapsedCollections: make(map[int]bool),
		collapsedFolders:     make(map[[2]int]bool),
		collectionList: widget.List{
			List: layout.List{Axis: layout.Vertical},
		},
	}
	st.urlEd.SingleLine = true
	st.urlEd.Submit = true
	st.treeRenameEd.SingleLine = true
	st.treeRenameEd.Submit = true
	st.envEditorNameEd.SingleLine = true
	st.envEditorNameEd.Submit = true
	st.requestAuth.init()
	st.environmentAuth.init()
	st.responseEd.ReadOnly = true

	var file *httpclient.File
	var err error
	if vault != nil {
		file, err = vault.LoadOrCreate(path)
	} else {
		file, err = httpclient.LoadOrCreate(path)
	}
	if err != nil {
		st.file = httpclient.DefaultFile()
		st.loadIssue = err
		st.status = "collection load error: " + err.Error()
	} else {
		st.file = file
		st.status = "loaded " + filepath.Base(path)
	}
	st.selectFirstRequest()
	return st
}

func (st *View) selectFirstRequest() {
	if st == nil || st.file == nil {
		return
	}
	for collectionIndex := range st.file.Collections {
		collection := &st.file.Collections[collectionIndex]
		if len(collection.Requests) > 0 {
			st.selectRequest(requestRef{collection: collectionIndex, folder: -1, request: 0})
			return
		}
		for folderIndex := range collection.Folders {
			if len(collection.Folders[folderIndex].Requests) == 0 {
				continue
			}
			st.selectRequest(requestRef{collection: collectionIndex, folder: folderIndex, request: 0})
			return
		}
	}
	st.addScratchRequest()
}

func (st *View) requestAt(ref requestRef) *httpclient.Request {
	if st == nil || st.file == nil || ref.collection < 0 || ref.collection >= len(st.file.Collections) {
		return nil
	}
	collection := &st.file.Collections[ref.collection]
	if ref.folder < 0 {
		if ref.request < 0 || ref.request >= len(collection.Requests) {
			return nil
		}
		return &collection.Requests[ref.request]
	}
	if ref.folder >= len(collection.Folders) {
		return nil
	}
	folder := &collection.Folders[ref.folder]
	if ref.request < 0 || ref.request >= len(folder.Requests) {
		return nil
	}
	return &folder.Requests[ref.request]
}

func (st *View) currentRequest() *httpclient.Request {
	if st == nil || !st.hasSelected {
		return nil
	}
	return st.requestAt(st.selected)
}

// OpenRequest shows a request, given by its place in the collections, in a tab.
func (st *View) OpenRequest(collection, folder, request int) {
	st.selectRequest(requestRef{collection: collection, folder: folder, request: request})
}

func (st *View) selectRequest(ref requestRef) {
	if st == nil || st.requestAt(ref) == nil {
		return
	}
	if st.hasSelected && st.selected == ref {
		st.treeSelected = httpCollectionRow{kind: "request", ref: ref}
		st.hasTreeSelected = true
		return
	}
	if st.hasSelected {
		st.applyEditorsToRequest()
	}
	st.selected = ref
	st.hasSelected = true
	st.treeSelected = httpCollectionRow{kind: "request", ref: ref}
	st.hasTreeSelected = true
	tabIndex := -1
	for index, open := range st.openTabs {
		if open == ref {
			tabIndex = index
			break
		}
	}
	if tabIndex < 0 {
		st.openTabs = append(st.openTabs, ref)
		tabIndex = len(st.openTabs) - 1
	}
	st.activeTab = tabIndex
	st.strip.Show(st.activeTab)
	st.syncEditorsFromRequest()
}

func (st *View) activateRequestTab(index int) bool {
	if st == nil || index < 0 || index >= len(st.openTabs) || index == st.activeTab {
		return false
	}
	st.applyEditorsToRequest()
	st.activeTab = index
	st.selected = st.openTabs[index]
	st.hasSelected = true
	st.treeSelected = httpCollectionRow{kind: "request", ref: st.selected}
	st.hasTreeSelected = true
	st.strip.Show(st.activeTab)
	st.syncEditorsFromRequest()
	return true
}

func (st *View) closeRequestTab(index int) bool {
	if st == nil || len(st.openTabs) <= 1 || index < 0 || index >= len(st.openTabs) {
		return false
	}
	st.applyEditorsToRequest()
	st.openTabs = append(st.openTabs[:index], st.openTabs[index+1:]...)
	if st.activeTab >= index {
		st.activeTab--
	}
	st.activeTab = max(min(st.activeTab, len(st.openTabs)-1), 0)
	st.strip.Closed(index, len(st.openTabs))
	st.selected = st.openTabs[st.activeTab]
	st.hasSelected = true
	st.treeSelected = httpCollectionRow{kind: "request", ref: st.selected}
	st.hasTreeSelected = true
	st.syncEditorsFromRequest()
	return true
}

func (st *View) addScratchRequest() bool {
	if st == nil || st.file == nil || len(st.openTabs) >= maxTabs {
		return false
	}
	collectionIndex := -1
	for index := range st.file.Collections {
		collection := &st.file.Collections[index]
		if collection.ID == "scratch" || strings.EqualFold(collection.Name, "Scratch requests") {
			collectionIndex = index
			break
		}
	}
	if collectionIndex < 0 {
		st.file.Collections = append(st.file.Collections, httpclient.Collection{
			ID:   "scratch",
			Name: "Scratch requests",
		})
		collectionIndex = len(st.file.Collections) - 1
	}
	st.applyEditorsToRequest()
	collection := &st.file.Collections[collectionIndex]
	baseName := "New request"
	name := baseName
	for suffix := 2; requestNameExists(collection, name); suffix++ {
		name = baseName + " " + strconv.Itoa(suffix)
	}
	collection.Requests = append(collection.Requests, httpclient.Request{
		ID:     "request-" + strconv.FormatInt(time.Now().UnixNano(), 36),
		Name:   name,
		Method: "GET",
		URL:    "{{base_url}}/",
	})
	ref := requestRef{collection: collectionIndex, folder: -1, request: len(collection.Requests) - 1}
	st.openTabs = append(st.openTabs, ref)
	st.activeTab = len(st.openTabs) - 1
	st.selected = ref
	st.hasSelected = true
	st.strip.Show(st.activeTab)
	st.dirty = true
	st.status = "new request · save to keep it"
	st.syncEditorsFromRequest()
	st.dirty = true
	return true
}

func requestNameExists(collection *httpclient.Collection, name string) bool {
	if collection == nil {
		return false
	}
	for _, request := range collection.Requests {
		if request.Name == name {
			return true
		}
	}
	for _, folder := range collection.Folders {
		for _, request := range folder.Requests {
			if request.Name == name {
				return true
			}
		}
	}
	return false
}

func (st *View) syncEditorsFromRequest() {
	request := st.currentRequest()
	if request == nil {
		return
	}
	st.method = request.Method
	st.urlEd.SetText(request.URL)
	st.queryEd.SetText(formatKeyValueLines(request.Query, "="))
	st.headersEd.SetText(formatKeyValueLines(request.Headers, ": "))
	st.requestAuth.set(request.Auth, true)
	st.bodyEd.SetText(request.Body)
	if request.Body != "" {
		st.detailMode = detailBody
	} else if !request.Auth.IsZero() {
		st.detailMode = detailAuth
	} else {
		st.detailMode = detailHeaders
	}
}

func (st *View) applyEditorsToRequest() {
	request := st.currentRequest()
	if request == nil {
		return
	}
	request.Method = strings.ToUpper(strings.TrimSpace(st.method))
	request.URL = strings.TrimSpace(st.urlEd.Text())
	request.Query = parseKeyValueLines(st.queryEd.Text(), "=")
	request.Headers = parseKeyValueLines(st.headersEd.Text(), ":")
	auth := st.requestAuth.value(true)
	auth.CredentialID = request.Auth.CredentialID
	request.Auth = auth
	request.Body = st.bodyEd.Text()
}

func (st *View) updateDirty() {
	request := st.currentRequest()
	if request == nil {
		st.dirty = false
		return
	}
	if request.Method != st.method ||
		request.URL != strings.TrimSpace(st.urlEd.Text()) ||
		formatKeyValueLines(request.Query, "=") != strings.TrimSpace(st.queryEd.Text()) ||
		formatKeyValueLines(request.Headers, ": ") != strings.TrimSpace(st.headersEd.Text()) ||
		!authEditorValueEqual(request.Auth, st.requestAuth.value(true)) ||
		request.Body != st.bodyEd.Text() {
		st.dirty = true
	}
}

func authEditorValueEqual(left, right httpclient.Auth) bool {
	left.CredentialID = ""
	right.CredentialID = ""
	return left == right
}

func formatKeyValueLines(items []httpclient.KeyValue, separator string) string {
	lines := make([]string, 0, len(items))
	for _, item := range items {
		prefix := ""
		if item.Disabled {
			prefix = "# "
		}
		lines = append(lines, prefix+item.Name+separator+item.Value)
	}
	return strings.Join(lines, "\n")
}

func parseKeyValueLines(value, separator string) []httpclient.KeyValue {
	lines := strings.Split(value, "\n")
	items := make([]httpclient.KeyValue, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		disabled := strings.HasPrefix(line, "#")
		if disabled {
			line = strings.TrimSpace(strings.TrimPrefix(line, "#"))
		}
		parts := strings.SplitN(line, separator, 2)
		name := strings.TrimSpace(parts[0])
		if name == "" {
			continue
		}
		item := httpclient.KeyValue{Name: name, Disabled: disabled}
		if len(parts) == 2 {
			item.Value = strings.TrimSpace(parts[1])
		}
		items = append(items, item)
	}
	return items
}

func (st *View) environmentValue() httpclient.Environment {
	if st == nil || st.file == nil || len(st.file.Environments) == 0 {
		return httpclient.Environment{Variables: map[string]string{}}
	}
	if st.environment < 0 || st.environment >= len(st.file.Environments) {
		st.environment = 0
	}
	environment := st.file.Environments[st.environment]
	environment.Variables = cloneStringMap(environment.Variables)
	return environment
}

func cloneStringMap(input map[string]string) map[string]string {
	out := make(map[string]string, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func cloneRequest(request httpclient.Request) httpclient.Request {
	request.Query = append([]httpclient.KeyValue(nil), request.Query...)
	request.Headers = append([]httpclient.KeyValue(nil), request.Headers...)
	return request
}

func (st *View) saveCollections() error {
	if st.loadIssue != nil {
		return fmt.Errorf("refusing to overwrite a collection file that did not load cleanly: %w", st.loadIssue)
	}
	st.applyEditorsToRequest()
	var err error
	if st.vault != nil {
		err = st.vault.Save(st.path, st.file)
	} else {
		err = httpclient.Save(st.path, st.file)
	}
	if err != nil {
		st.status = "save failed: " + err.Error()
		return err
	}
	st.dirty = false
	st.status = "saved " + filepath.Base(st.path)
	return nil
}

func (st *View) startRequest() {
	if st.sending {
		return
	}
	st.applyEditorsToRequest()
	request := st.currentRequest()
	if request == nil {
		st.status = "no request selected"
		return
	}
	requestCopy := cloneRequest(*request)
	environment := st.environmentValue()
	ctx, cancel := context.WithCancel(context.Background())
	st.cancel = cancel
	st.sending = true
	st.status = "sending " + requestCopy.Method + " " + httpclient.ExpandVariables(requestCopy.URL, environment.Variables)
	sender := st.sender
	if sender == nil {
		sender = httpclient.Send
	}
	go func() {
		response := sender(ctx, requestCopy, environment)
		select {
		case st.resultCh <- clientResult{response: response}:
		default:
		}
		if st.invalidate != nil {
			st.invalidate()
		}
	}()
}

func (st *View) pollResult() {
	if st == nil {
		return
	}
	select {
	case result := <-st.resultCh:
		st.response = result.response
		st.sending = false
		st.cancel = nil
		if result.response.Err != nil {
			st.status = "request failed: " + result.response.Err.Error()
		} else {
			st.status = fmt.Sprintf("%s · %s · %s", result.response.Status, formatDuration(result.response.Duration), formatBytes(result.response.Size))
		}
		st.updateResponseEditor()
	default:
	}
}

func (st *View) updateResponseEditor() {
	if st == nil {
		return
	}
	if st.response.Err != nil {
		st.responseEd.SetText(st.response.Err.Error())
		return
	}
	switch st.responseMode {
	case responseRaw:
		st.responseEd.SetText(string(st.response.Body))
	case responseHeaders:
		st.responseEd.SetText(formatKeyValueLines(st.response.Headers, ": "))
	default:
		body := httpclient.PrettyBody(st.response.Body)
		if st.response.Truncated {
			body += "\n\n[ response truncated at 4 MiB ]"
		}
		st.responseEd.SetText(body)
	}
}

func formatDuration(duration time.Duration) string {
	if duration < time.Millisecond {
		return duration.Round(time.Microsecond).String()
	}
	return duration.Round(time.Millisecond).String()
}

func formatBytes(size int64) string {
	switch {
	case size < 1024:
		return strconv.FormatInt(size, 10) + " B"
	case size < 1024*1024:
		return fmt.Sprintf("%.1f KiB", float64(size)/1024)
	default:
		return fmt.Sprintf("%.1f MiB", float64(size)/(1024*1024))
	}
}

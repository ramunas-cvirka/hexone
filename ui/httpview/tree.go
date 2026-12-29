// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/widget"

	"hexone/httpclient"
)

type httpCollectionRow struct {
	kind              string
	label             string
	ref               requestRef
	expanded          bool
	depth             int
	last              bool
	hasChildren       bool
	ancestorContinues []bool
}

func (st *View) collectionRows() []httpCollectionRow {
	if st == nil || st.file == nil {
		return nil
	}
	rows := make([]httpCollectionRow, 0)
	for collectionIndex, collection := range st.file.Collections {
		collectionCollapsed := st.collapsedCollections[collectionIndex]
		collectionLast := collectionIndex == len(st.file.Collections)-1
		rootChildCount := len(collection.Requests) + len(collection.Folders)
		rows = append(rows, httpCollectionRow{
			kind:        "collection",
			label:       collection.Name,
			ref:         requestRef{collection: collectionIndex, folder: -1, request: -1},
			expanded:    rootChildCount > 0 && !collectionCollapsed,
			depth:       0,
			last:        collectionLast,
			hasChildren: rootChildCount > 0,
		})
		if collectionCollapsed {
			continue
		}
		rootChildIndex := 0
		for requestIndex, request := range collection.Requests {
			childLast := rootChildIndex == rootChildCount-1
			rows = append(rows, httpCollectionRow{
				kind:              "request",
				label:             request.Name,
				ref:               requestRef{collection: collectionIndex, folder: -1, request: requestIndex},
				depth:             1,
				last:              childLast,
				ancestorContinues: []bool{!collectionLast},
			})
			rootChildIndex++
		}
		for folderIndex, folder := range collection.Folders {
			folderCollapsed := st.collapsedFolders[[2]int{collectionIndex, folderIndex}]
			folderLast := rootChildIndex == rootChildCount-1
			rows = append(rows, httpCollectionRow{
				kind:              "folder",
				label:             folder.Name,
				ref:               requestRef{collection: collectionIndex, folder: folderIndex, request: -1},
				expanded:          len(folder.Requests) > 0 && !folderCollapsed,
				depth:             1,
				last:              folderLast,
				hasChildren:       len(folder.Requests) > 0,
				ancestorContinues: []bool{!collectionLast},
			})
			if folderCollapsed {
				rootChildIndex++
				continue
			}
			for requestIndex, request := range folder.Requests {
				rows = append(rows, httpCollectionRow{
					kind:              "request",
					label:             request.Name,
					ref:               requestRef{collection: collectionIndex, folder: folderIndex, request: requestIndex},
					depth:             2,
					last:              requestIndex == len(folder.Requests)-1,
					ancestorContinues: []bool{!collectionLast, !folderLast},
				})
			}
			rootChildIndex++
		}
	}
	return rows
}

func sameTreeRow(left, right httpCollectionRow) bool {
	return left.kind == right.kind && left.ref == right.ref
}

func findTreeRow(rows []httpCollectionRow, selected httpCollectionRow) int {
	for index := range rows {
		if sameTreeRow(rows[index], selected) {
			return index
		}
	}
	return -1
}

func (st *View) selectKeyboardTreeRow(row httpCollectionRow) bool {
	if st == nil {
		return false
	}
	changed := !st.hasTreeSelected || !sameTreeRow(st.treeSelected, row)
	if row.kind == "request" {
		st.selectRequest(row.ref)
	} else {
		st.treeSelected = row
		st.hasTreeSelected = true
	}
	return changed
}

func (st *View) selectFirstKeyboardTreeRow() bool {
	rows := st.collectionRows()
	if len(rows) == 0 {
		return false
	}
	return st.selectKeyboardTreeRow(rows[0])
}

// navigateCollectionTree follows the HTTP client's protocol-analyzer tree
// convention: Left enters a branch and Right returns to its parent. Up and
// Down simply visit every visible row in paint order.
func (st *View) navigateCollectionTree(name key.Name) (int, bool) {
	rows := st.collectionRows()
	if len(rows) == 0 {
		return 0, false
	}
	current := findTreeRow(rows, st.treeSelected)
	if !st.hasTreeSelected || current < 0 {
		st.selectKeyboardTreeRow(rows[0])
		return 0, true
	}

	target := current
	row := rows[current]
	switch name {
	case key.NameUpArrow:
		if current > 0 {
			target = current - 1
		}
	case key.NameDownArrow:
		if current+1 < len(rows) {
			target = current + 1
		}
	case key.NameLeftArrow:
		if row.kind == "request" || !row.hasChildren {
			return current, false
		}
		if row.kind == "collection" {
			st.collapsedCollections[row.ref.collection] = false
		} else {
			st.collapsedFolders[[2]int{row.ref.collection, row.ref.folder}] = false
		}
		rows = st.collectionRows()
		current = findTreeRow(rows, row)
		if current >= 0 && current+1 < len(rows) && rows[current+1].depth == row.depth+1 {
			target = current + 1
		} else {
			return max(current, 0), false
		}
	case key.NameRightArrow:
		if row.kind == "collection" {
			return current, false
		}
		parent := httpCollectionRow{
			kind:  "collection",
			ref:   requestRef{collection: row.ref.collection, folder: -1, request: -1},
			depth: 0,
		}
		if row.kind == "request" && row.ref.folder >= 0 {
			parent.kind = "folder"
			parent.ref.folder = row.ref.folder
			parent.depth = 1
		}
		target = findTreeRow(rows, parent)
		if target < 0 {
			return current, false
		}
	default:
		return current, false
	}
	if target == current {
		return current, false
	}
	return target, st.selectKeyboardTreeRow(rows[target])
}

func (st *View) ensureRequestClicks(count int) {
	if count <= cap(st.requestClicks) {
		st.requestClicks = st.requestClicks[:count]
		return
	}
	clicks := make([]widget.Clickable, count)
	copy(clicks, st.requestClicks)
	st.requestClicks = clicks
}

func (st *View) ensureGroupClicks(count int) {
	if count <= cap(st.groupClicks) {
		st.groupClicks = st.groupClicks[:count]
		return
	}
	clicks := make([]widget.Clickable, count)
	copy(clicks, st.groupClicks)
	st.groupClicks = clicks
}

func (st *View) selectTreeGroup(row httpCollectionRow) {
	if st == nil || (row.kind != "collection" && row.kind != "folder") {
		return
	}
	st.treeSelected = row
	st.hasTreeSelected = true
	if row.kind == "collection" {
		st.collapsedCollections[row.ref.collection] = !st.collapsedCollections[row.ref.collection]
		return
	}
	key := [2]int{row.ref.collection, row.ref.folder}
	st.collapsedFolders[key] = !st.collapsedFolders[key]
}

func (st *View) beginTreeRename(row httpCollectionRow) bool {
	if st == nil || (row.kind != "collection" && row.kind != "folder" && row.kind != "request") {
		return false
	}
	name, ok := st.treeRenameName(row.kind, row.ref)
	if !ok {
		return false
	}
	if st.treeRenameActive {
		st.finishTreeRename(true)
	}
	st.treeRenameKind = row.kind
	st.treeRenameRef = row.ref
	st.treeRenameOriginal = name
	st.treeRenameEd.SetText(name)
	st.treeRenameEd.SetCaret(0, st.treeRenameEd.Len())
	st.treeRenameActive = true
	st.treeRenameFocus = true
	return true
}

func (st *View) finishTreeRename(commit bool) bool {
	if st == nil || !st.treeRenameActive {
		return false
	}
	changed := false
	if commit {
		name := strings.TrimSpace(st.treeRenameEd.Text())
		if name == "" {
			name = st.treeRenameOriginal
		}
		changed = st.setTreeRenameName(st.treeRenameKind, st.treeRenameRef, name)
		if changed {
			st.dirty = true
			st.status = "renamed to " + name
		}
	}
	st.treeRenameActive = false
	st.treeRenameFocus = false
	st.treeRenameKind = ""
	st.treeRenameRef = requestRef{}
	st.treeRenameOriginal = ""
	return changed
}

func (st *View) treeRenameName(kind string, ref requestRef) (string, bool) {
	if st == nil || st.file == nil {
		return "", false
	}
	switch kind {
	case "collection":
		if ref.collection < 0 || ref.collection >= len(st.file.Collections) {
			return "", false
		}
		return st.file.Collections[ref.collection].Name, true
	case "folder":
		if ref.collection < 0 || ref.collection >= len(st.file.Collections) || ref.folder < 0 || ref.folder >= len(st.file.Collections[ref.collection].Folders) {
			return "", false
		}
		return st.file.Collections[ref.collection].Folders[ref.folder].Name, true
	case "request":
		request := st.requestAt(ref)
		if request == nil {
			return "", false
		}
		return request.Name, true
	default:
		return "", false
	}
}

func (st *View) setTreeRenameName(kind string, ref requestRef, name string) bool {
	current, ok := st.treeRenameName(kind, ref)
	if !ok || current == name {
		return false
	}
	switch kind {
	case "collection":
		st.file.Collections[ref.collection].Name = name
	case "folder":
		st.file.Collections[ref.collection].Folders[ref.folder].Name = name
	case "request":
		st.requestAt(ref).Name = name
	}
	if st.hasTreeSelected && st.treeSelected.kind == kind && st.treeSelected.ref == ref {
		st.treeSelected.label = name
	}
	return true
}

func (st *View) treeRenameMatches(row httpCollectionRow) bool {
	return st != nil && st.treeRenameActive && st.treeRenameKind == row.kind && st.treeRenameRef == row.ref
}

func (st *View) deleteTreeRow(row httpCollectionRow) bool {
	if st == nil || st.file == nil || row.ref.collection < 0 || row.ref.collection >= len(st.file.Collections) {
		return false
	}
	st.applyEditorsToRequest()
	deletedName := row.label
	collection := &st.file.Collections[row.ref.collection]
	switch row.kind {
	case "collection":
		deletedName = collection.Name
		st.file.Collections = append(st.file.Collections[:row.ref.collection], st.file.Collections[row.ref.collection+1:]...)
	case "folder":
		if row.ref.folder < 0 || row.ref.folder >= len(collection.Folders) {
			return false
		}
		deletedName = collection.Folders[row.ref.folder].Name
		collection.Folders = append(collection.Folders[:row.ref.folder], collection.Folders[row.ref.folder+1:]...)
	case "request":
		request := st.requestAt(row.ref)
		if request == nil {
			return false
		}
		deletedName = request.Name
		if row.ref.folder < 0 {
			collection.Requests = append(collection.Requests[:row.ref.request], collection.Requests[row.ref.request+1:]...)
		} else {
			folder := &collection.Folders[row.ref.folder]
			folder.Requests = append(folder.Requests[:row.ref.request], folder.Requests[row.ref.request+1:]...)
		}
	default:
		return false
	}
	st.openTabs = nil
	st.activeTab = 0
	st.strip.Scroll = 0
	st.hasSelected = false
	st.hasTreeSelected = false
	st.collapsedCollections = make(map[int]bool)
	st.collapsedFolders = make(map[[2]int]bool)
	st.selectFirstRequest()
	st.dirty = true
	st.status = "deleted " + deletedName
	return true
}

func (st *View) selectedTreeTarget() (collection, folder int) {
	if st == nil || st.file == nil || len(st.file.Collections) == 0 {
		return -1, -1
	}
	if st.hasTreeSelected {
		collection = st.treeSelected.ref.collection
		folder = st.treeSelected.ref.folder
		if collection >= 0 && collection < len(st.file.Collections) {
			if folder >= 0 && folder < len(st.file.Collections[collection].Folders) {
				return collection, folder
			}
			return collection, -1
		}
	}
	if st.hasSelected && st.selected.collection >= 0 && st.selected.collection < len(st.file.Collections) {
		return st.selected.collection, st.selected.folder
	}
	return 0, -1
}

func uniqueCollectionName(collections []httpclient.Collection, base string) string {
	name := base
	for suffix := 2; ; suffix++ {
		exists := false
		for _, collection := range collections {
			if strings.EqualFold(collection.Name, name) {
				exists = true
				break
			}
		}
		if !exists {
			return name
		}
		name = base + " " + strconv.Itoa(suffix)
	}
}

func uniqueFolderName(folders []httpclient.Folder, base string) string {
	name := base
	for suffix := 2; ; suffix++ {
		exists := false
		for _, folder := range folders {
			if strings.EqualFold(folder.Name, name) {
				exists = true
				break
			}
		}
		if !exists {
			return name
		}
		name = base + " " + strconv.Itoa(suffix)
	}
}

func uniqueRequestName(requests []httpclient.Request, base string) string {
	name := base
	for suffix := 2; ; suffix++ {
		exists := false
		for _, request := range requests {
			if strings.EqualFold(request.Name, name) {
				exists = true
				break
			}
		}
		if !exists {
			return name
		}
		name = base + " " + strconv.Itoa(suffix)
	}
}

func (st *View) addCollection() bool {
	if st == nil || st.file == nil {
		return false
	}
	st.applyEditorsToRequest()
	name := uniqueCollectionName(st.file.Collections, "New collection")
	st.file.Collections = append(st.file.Collections, httpclient.Collection{
		ID:   "collection-" + strconv.FormatInt(time.Now().UnixNano(), 36),
		Name: name,
	})
	index := len(st.file.Collections) - 1
	st.treeSelected = httpCollectionRow{kind: "collection", label: name, ref: requestRef{collection: index, folder: -1, request: -1}}
	st.hasTreeSelected = true
	st.dirty = true
	st.status = "added " + name
	return true
}

func (st *View) addFolderToSelection() bool {
	collectionIndex, _ := st.selectedTreeTarget()
	if collectionIndex < 0 {
		return false
	}
	st.applyEditorsToRequest()
	collection := &st.file.Collections[collectionIndex]
	name := uniqueFolderName(collection.Folders, "New folder")
	collection.Folders = append(collection.Folders, httpclient.Folder{Name: name})
	folderIndex := len(collection.Folders) - 1
	delete(st.collapsedCollections, collectionIndex)
	st.treeSelected = httpCollectionRow{kind: "folder", label: name, ref: requestRef{collection: collectionIndex, folder: folderIndex, request: -1}}
	st.hasTreeSelected = true
	st.dirty = true
	st.status = "added " + name
	return true
}

func (st *View) addRequestToSelection() bool {
	collectionIndex, folderIndex := st.selectedTreeTarget()
	if collectionIndex < 0 {
		return false
	}
	st.applyEditorsToRequest()
	request := httpclient.Request{
		ID:     "request-" + strconv.FormatInt(time.Now().UnixNano(), 36),
		Method: "GET",
		URL:    "{{base_url}}/",
	}
	var ref requestRef
	if folderIndex >= 0 {
		folder := &st.file.Collections[collectionIndex].Folders[folderIndex]
		request.Name = uniqueRequestName(folder.Requests, "New request")
		folder.Requests = append(folder.Requests, request)
		ref = requestRef{collection: collectionIndex, folder: folderIndex, request: len(folder.Requests) - 1}
		delete(st.collapsedFolders, [2]int{collectionIndex, folderIndex})
	} else {
		collection := &st.file.Collections[collectionIndex]
		request.Name = uniqueRequestName(collection.Requests, "New request")
		collection.Requests = append(collection.Requests, request)
		ref = requestRef{collection: collectionIndex, folder: -1, request: len(collection.Requests) - 1}
	}
	delete(st.collapsedCollections, collectionIndex)
	st.selectRequest(ref)
	st.dirty = true
	st.status = "added " + request.Name
	return true
}

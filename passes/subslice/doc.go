// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package subslice defines an Analyzer that reports small slices and
// substrings that keep a large array in memory.
//
// The analyzer is an experiment. It is under development and does not report
// any diagnostics yet.
//
// # Analyzer subslice
//
// subslice: report small slices that keep a large array in memory
//
// A slice refers to its underlying array, and the garbage collector keeps the
// whole array for as long as any slice of it is in use. The same is true of
// substrings. Storing a small part of a large value somewhere long-lived
// therefore keeps all of it.
//
// For example, this function keeps the full contents of every file it reads,
// although it needs only 16 bytes of each:
//
//	var headers = map[string][]byte{}
//
//	func load(name string) error {
//		data, err := os.ReadFile(name)
//		if err != nil {
//			return err
//		}
//		if len(data) < 16 {
//			return errors.New("file is too short")
//		}
//		headers[name] = data[:16]
//		return nil
//	}
//
// Storing a copy lets the garbage collector free the rest:
//
//	headers[name] = bytes.Clone(data[:16])
//
// For strings, use strings.Clone. Limiting the capacity, as in data[:16:16],
// does not help, because the slice still refers to the same array.
package subslice

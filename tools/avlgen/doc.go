// Command avlgen maintains the AVL parameter tables of the teltonika package.
//
// It has these subcommands:
//
//   - fetch downloads the "<MODEL>_Teltonika_Data_Sending_Parameters_ID" pages
//     of the Teltonika wiki into a directory, with a manifest.json that records
//     the revision, the fetch time and a SHA-256 of each page.
//   - templates rebuilds the model to template-family map from raw wikitext.
//   - parse reads the rendered pages and writes the compact, de-duplicated
//     specification (rows.json and models.json).
//   - genmodel writes the Model enum of the library from that specification.
//   - stats prints the measurements that decide how per-model meanings work.
//
// A typical run:
//
//	go run . fetch -source view -out wiki-html
//	go run . parse -in wiki-html -out spec
//	go run . genmodel -spec spec -out ../../model_gen.go
//
// The tool is its own Go module so that the teltonika library stays free of
// dependencies: golang.org/x/net/html is a dependency of this module only. The
// fetcher is polite on purpose: one request at a time, a pause between
// requests, retries with backoff, and a generic User-Agent.
package main

//go:build lumaflow

package main

// Release bundles only ship the business composition. A missing environment
// variable must not silently enable the development platform.
const businessEdition = true

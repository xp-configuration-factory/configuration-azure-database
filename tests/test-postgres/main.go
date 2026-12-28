// Package main generates the composition tests for a PostgreSQL SQLInstance.
package main

import (
	"fmt"
	"os"

	"sigs.k8s.io/yaml"

	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

func main() {
	var tests []metav1alpha1.CompositionTest
	for _, c := range testCases() {
		tests = append(tests, c.compositionTest())
	}
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

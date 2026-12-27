package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/tyjet/spndng/internal/bpe"
)

func main() {
	var vocabularyFilename string
	flag.StringVar(&vocabularyFilename, "vocabulary", "assets/vocabulary", "path to vocabulary [optional] [defaults to vocabulary]")
	flag.StringVar(&vocabularyFilename, "v", "assets/vocabulary", "path to vocabulary [optional] [defaults to vocabulary]")

	var filename string
	flag.StringVar(&filename, "in", "", "file to load tokens from [optional]")

	flag.Parse()

	var tokensString []string
	if len(filename) > 0 {
		rawTokens, err := os.ReadFile(filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error reading input file: %v\n", err)
			os.Exit(1)
		}

		tokensString = strings.Split(string(rawTokens), " ")
	} else {
		if len(flag.Args()) == 0 {
			fmt.Fprintln(os.Stderr, "missing tokens argument")
			os.Exit(1)
		}
		tokensString = strings.Split(flag.Args()[0], " ")
	}

	tokens := make([]uint16, len(tokensString))
	for idx, token := range tokensString {
		t, err := strconv.ParseUint(token, 10, 16)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error parsing tokens: %v\n", err)
			os.Exit(1)
		}

		tokens[idx] = uint16(t)
	}

	f, err := os.Open(vocabularyFilename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening vocabulary file: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	var vocabulary []bpe.Pair
	scanner := bufio.NewScanner(f)
	idx := 1
	for scanner.Scan() {
		line := scanner.Text()
		elements := strings.Split(line, " ")
		if len(elements) != 2 {
			fmt.Fprintf(os.Stderr, "error parsing %s [line: %d] expected pair of tokens, found %d\n", vocabularyFilename, idx, len(elements))
			os.Exit(1)
		}

		hd, err := strconv.ParseUint(elements[0], 10, 16)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error parsing %s [line: %d col: 1]: %v\n", vocabularyFilename, idx, err)
			os.Exit(1)
		}

		tl, err := strconv.ParseUint(elements[1], 10, 16)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error parsing %s [line: %d col: %d]: %v\n", vocabularyFilename, idx, 2+len(elements[0]), err)
			os.Exit(1)
		}

		vocabulary = append(vocabulary, bpe.Pair{Hd: uint16(hd), Tl: uint16(tl)})
	}

	var decoded []byte
	decoded = decodeTokens(tokens, decoded, vocabulary)
	fmt.Println(string(decoded))
}

func decodeTokens(tokens []uint16, decoded []byte, vocabulary []bpe.Pair) []byte {
	if len(tokens) == 0 {
		return decoded
	}
	if tokens[0] < 256 {
		next := append(decoded, byte(tokens[0]))
		if len(tokens) == 1 {
			return next
		}

		return decodeTokens(tokens[1:], next, vocabulary)
	}

	if tokens[0] >= uint16(len(vocabulary)+256) {
		next := append(decoded, 0xEF, 0xBF, 0xBD)
		if len(tokens) == 1 {
			return next
		}

		return decodeTokens(tokens[1:], next, vocabulary)
	}

	pair := vocabulary[tokens[0]-256]
	next := slices.Insert(tokens[1:], 0, pair.Hd, pair.Tl)
	return decodeTokens(next, decoded, vocabulary)
}

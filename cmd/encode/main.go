package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/tyjet/spndng/internal/bpe"
	"github.com/tyjet/spndng/internal/re"
)

func main() {
	var vocabularyFilename string
	flag.StringVar(&vocabularyFilename, "vocabulary", "assets/vocabulary", "path to vocabulary [optional] [defaults to vocabulary]")
	flag.StringVar(&vocabularyFilename, "v", "assets/vocabulary", "path to vocabulary [optional] [defaults to vocabulary]")

	var filename string
	flag.StringVar(&filename, "in", "", "file to load raw input string from [optional]")

	var outFilename string
	flag.StringVar(&outFilename, "out", "", "file to write encoded tokens to [optional]")

	flag.Parse()

	var input string
	if len(filename) > 0 {
		rawInput, err := os.ReadFile(filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error reading input file: %v\n", err)
			os.Exit(1)
		}
		input = string(rawInput)

	} else {
		if len(flag.Args()) == 0 {
			fmt.Fprintln(os.Stderr, "missing tokens argument")
			os.Exit(1)
		}
		input = flag.Args()[0]
	}

	f, err := os.Open(vocabularyFilename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening vocabulary file: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	vocabulary := make(map[bpe.Pair]uint16)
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

		pair := bpe.Pair{Hd: uint16(hd), Tl: uint16(tl)}
		vocabulary[pair] = uint16(255 + idx)
		idx++
	}

	tokens := encode(input, vocabulary)
	var sb strings.Builder
	for idx, token := range tokens {
		sb.WriteString(strconv.FormatUint(uint64(token), 10))
		if idx < len(tokens)-1 {
			sb.WriteString(" ")
		}
	}
	if outFilename != "" {
		f, err := os.Create(outFilename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error creating %s: %v\n", outFilename, err)
			os.Exit(1)
		}
		defer f.Close()

		if _, err = f.WriteString(sb.String()); err != nil {
			fmt.Fprintf(os.Stderr, "error writing output to %s: %v\n", outFilename, err)
		}
	} else {
		fmt.Println(sb.String())
	}
}

func encode(input string, vocabulary map[bpe.Pair]uint16) []uint16 {
	boundaries := re.Regexp.FindAllString(input, -1)
	var allOutput []uint16
	for _, boundary := range boundaries {
		if len(boundary) == 0 {
			continue
		}

		if len(boundary) == 1 {
			allOutput = append(allOutput, uint16(boundary[0]))
			continue
		}

		output := make([]uint16, len(boundary))
		for idx, in := range []byte(boundary) {
			output[idx] = uint16(in)
		}

		done := false
		idx := 0
		for {
			output, done = encodeTokens(output, vocabulary)
			if done {
				break
			}

			if idx > 100 {
				fmt.Fprintln(os.Stderr, "failed to encode after 100 rounds")
				break
			}
		}

		allOutput = append(allOutput, output...)
	}

	return allOutput
}

func encodeTokens(tokens []uint16, vocabulary map[bpe.Pair]uint16) ([]uint16, bool) {
	var result []uint16
	idx := 0
	for idx < len(tokens) {
		if idx == len(tokens)-1 {
			result = append(result, tokens[idx])
			idx++
		} else {
			pair := bpe.Pair{Hd: tokens[idx], Tl: tokens[idx+1]}
			if token, ok := vocabulary[pair]; ok {
				result = append(result, token)
				idx += 2
			} else {
				result = append(result, tokens[idx])
				idx++
			}
		}
	}

	done := len(result) == len(tokens)
	return result, done
}

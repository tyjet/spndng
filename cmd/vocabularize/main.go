package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"

	"github.com/tyjet/spndng/internal/bpe"
	"github.com/tyjet/spndng/internal/re"
)

type stat struct {
	pair  bpe.Pair
	count int
}

func main() {
	var filename string
	flag.StringVar(&filename, "in", "", "path to input file [optional]")

	var outFilename string
	flag.StringVar(&outFilename, "out", "", "path to output log file [optional] [requires verbose]")

	var desiredVocabSize int
	flag.IntVar(&desiredVocabSize, "vocab-size", 300, "vocabulary size [optional] [defaults to 300]")
	flag.IntVar(&desiredVocabSize, "vs", 300, "vocabulary size [optional] [defaults to 300]")

	var minOccurrences int
	flag.IntVar(&minOccurrences, "occurrences", 3, "minimum nember of occurences of a byte-pair [optional] [defaults to 3]")
	flag.IntVar(&minOccurrences, "o", 3, "minimum nember of occurences of a byte-pair [optional] [defaults to 3]")

	var vocabularyFilename string
	flag.StringVar(&vocabularyFilename, "vocabulary", "vocabulary", "path to output vocabulary file [optional] [default vocabulary]")
	flag.StringVar(&vocabularyFilename, "v", "vocabulary", "path to output vocabulary file [optional] [default vocabulary]")

	var verbose bool
	flag.BoolVar(&verbose, "verbose", false, "show verbose output [optional] [default to false]")

	flag.Parse()

	var bytes []byte
	var err error
	if len(filename) > 0 {
		bytes, err = os.ReadFile(filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error reading %s: %v\n", filename, err)
			os.Exit(1)
		}
	} else {
		stat, err := os.Stdin.Stat()
		if err != nil {
			fmt.Fprintf(os.Stderr, "error getting stdin info: %v\n", err)
			os.Exit(1)
		}
		if (stat.Mode() & os.ModeCharDevice) == 0 {
			bytes, err = io.ReadAll(os.Stdin)
			if err != nil {
				fmt.Fprintf(os.Stderr, "error reading stdin: %v\n", err)
				os.Exit(1)
			}
		} else {
			if len(flag.Args()) == 0 {
				fmt.Fprint(os.Stderr, "error reading input UTF-8 encoded string\n")
				os.Exit(1)
			}

			bytes = []byte(flag.Args()[0])
		}
	}

	if len(bytes) == 0 {
		fmt.Fprint(os.Stderr, "no input bytes provided\n")
		os.Exit(1)
	}

	boundaries := re.Regexp.FindAllString(string(bytes), -1)

	encs := make([][]uint16, len(boundaries))
	for idx, boundary := range boundaries {
		enc := make([]uint16, len(boundary))
		for jdx, el := range boundary {
			enc[jdx] = uint16(el)
		}
		encs[idx] = enc
	}

	vocabSize := 255
	idx := 0

	var vocabulary []bpe.Pair
	for vocabSize < desiredVocabSize {
		sts := stats(encs)
		if sts[0].count < minOccurrences {
			fmt.Printf("[STOPPING] Max byte-pair occurneces is %d, below the %d minimum threshold.\n", sts[0].count, minOccurrences)
			break
		}

		vocabSize++
		vocabulary = append(vocabulary, sts[0].pair)
		for jdx, enc := range encs {
			encs[jdx] = merge(enc, sts[0].pair.Hd, sts[0].pair.Tl, uint16(vocabSize))
			if verbose {
				printStatus(enc, sts, idx, outFilename)
			}
		}
		idx++
	}

	fmt.Println("Final vocabulary size:", vocabSize)
	for idx, pair := range vocabulary {
		if pair.Hd < 256 && pair.Tl < 256 {
			fmt.Printf("%d maps to \"%s%s\"\n", idx+256, string(byte(pair.Hd)), string(byte(pair.Tl)))
		} else if pair.Hd < 256 {
			fmt.Printf("%d maps to \"{%s}%d\"\n", idx+256, string(byte(pair.Hd)), pair.Tl)
		} else if pair.Tl < 256 {
			fmt.Printf("%d maps to \"{%d}%s\"\n", idx+256, pair.Hd, string(byte(pair.Tl)))
		} else {
			fmt.Printf("%d maps to \"{%d}{%d}\"\n", idx+256, pair.Hd, pair.Tl)
		}
	}

	encLen := 0
	for _, enc := range encs {
		encLen += len(enc)
	}
	fmt.Printf("Final compression ratio: %5.3f\n", float64(len(bytes))/float64(encLen))

	f, err := os.Create("assets/" + vocabularyFilename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error creating %s: %v\n", vocabularyFilename, err)
		os.Exit(1)
	}
	defer f.Close()

	for _, pair := range vocabulary {
		hd := strconv.FormatUint(uint64(pair.Hd), 10)
		tl := strconv.FormatUint(uint64(pair.Tl), 10)
		line := hd + " " + tl + "\n"
		f.WriteString(line)
		fmt.Print(line)
	}
}

func stats(encs [][]uint16) []stat {
	tmp := make(map[uint32]int)
	for _, enc := range encs {
		for idx := range len(enc) - 1 {
			key := uint32(enc[idx])<<16 | uint32(enc[idx+1])
			count, ok := tmp[key]
			if ok {
				count = count + 1
			} else {
				count = 1
			}
			tmp[key] = count
		}
	}

	result := make([]stat, len(tmp))
	idx := 0
	for key, count := range tmp {
		hd := uint16((key & 0xFFFF0000) >> 16)
		tl := uint16(key & 0x0000FFFF)
		pair := bpe.Pair{Hd: hd, Tl: tl}
		result[idx] = stat{pair: pair, count: count}
		idx++
	}

	slices.SortFunc(result, func(a, b stat) int {
		return cmp.Compare(b.count, a.count)
	})
	return result
}

func merge(enc []uint16, hd, tl, next uint16) []uint16 {
	var result []uint16

	idx := 0
	for idx < len(enc) {
		if enc[idx] == hd && idx < len(enc)-1 && enc[idx+1] == tl {
			result = append(result, next)
			idx += 2
		} else {
			result = append(result, enc[idx])
			idx++
		}
	}
	return result
}

func printStatus(enc []uint16, stats []stat, idx int, outFilename string) {
	var w io.WriteCloser
	var err error
	if outFilename != "" {
		w, err = os.Create(outFilename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error creating %s: %v\n", outFilename, err)
			fmt.Fprintln(os.Stderr, "defaulting to stdout", outFilename, err)
			w = os.Stdout
		} else {
			defer w.Close()
		}
	} else {
		w = os.Stdout
	}
	fmt.Fprintf(w, "======Iteration %d======\n", idx)
	for _, stat := range stats {
		hd := stat.pair.Hd
		tl := stat.pair.Tl
		if hd < 256 && tl < 256 {
			fmt.Fprintf(w, "(%s, %s): %d\n", string(byte(hd)), string(byte(tl)), stat.count)
		} else if hd < 256 {
			fmt.Fprintf(w, "(%s, %3d): %d\n", string(byte(hd)), tl, stat.count)
		} else if tl < 256 {
			fmt.Fprintf(w, "(%3d, %s): %d\n", hd, string(byte(tl)), stat.count)
		} else {
			fmt.Fprintf(w, "(%3d, %3d): %d\n", hd, tl, stat.count)
		}
	}

	fmt.Fprint(w, "After merge: ")
	for _, el := range enc {
		if el < 256 {
			fmt.Fprint(w, string(byte(el)))
		} else {
			fmt.Fprint(w, el)
		}
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w)
}

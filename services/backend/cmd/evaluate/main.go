// evaluate is an evaluation-only adapter. It never inserts public recordings as
// device data. Input contains counts resampled to 500 Hz ECG / 100 Hz PPG.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/processing"
	"os"
)

func main() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 65536), 1024*1024)
	state := processing.State{}
	encoder := json.NewEncoder(os.Stdout)
	seq := uint64(0)
	for scanner.Scan() {
		var p processing.Payload
		if err := json.Unmarshal(scanner.Bytes(), &p); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if len(p.Records) == 0 {
			continue
		}
		b := model.RawBatch{ID: int64(seq + 1), DeviceID: "public-dataset-evaluation-only", SessionID: "evaluation", Sequence: seq, EndUS: p.Records[len(p.Records)-1].T, Payload: append([]byte(nil), scanner.Bytes()...)}
		out := processing.Process(state, b)
		for _, kind := range []string{"events", "measurements"} {
			for _, r := range out[kind] {
				if err := encoder.Encode(r); err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
			}
		}
		seq++
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

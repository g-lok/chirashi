package engine

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

type deviceSpec struct {
	maxSlices int
}

// deviceMaxSlices is the single source of truth for per-output-file slice
// limits. A zero value means the output format has no hard slice cap.
//
// Aliases are listed explicitly as defence in depth, but canonicalFormat is
// applied before dispatch so aliases never bypass a limit.
var deviceMaxSlices = map[string]int{
	"wav":             0, // unlimited
	"pti":             48,
	"ot":              64,
	"aif":             0,
	"aiff":            0,
	"aif-op1":         24,
	"caf":             0,
	"xy":              24,
	"move":            16,
	"ablpreset":       16,
	"ablpresetbundle": 16,
	"el":              64,
	"dt2pst":          64,
	"xrni":            92, // MIDI 36..127
	"adv":             0,
	"als":             0,
	"adg":             92, // MIDI 36..127
	"eldrum":          eldrumMaxSlots,
	"deluge":          delugeMaxPads,
	"blackbox":        blackboxMaxSlices,
	"bento":           bentoMaxSlices,
	"bento-kit":       bentoKitMaxPads,
	"bentokit":        bentoKitMaxPads,
	"sp404":           160,
	"sp404mk2":        160,
	"pgm":             64,
	"sxt":             104, // MIDI 24..127
	"nnxt":            104,
	"xpm":             128,
	"multisample":     104, // MIDI 24..127
	"bw":              104,
	"rx2":             1024,
	"tx16w":           0,
	"txw":             0,
	"sfz":             0,
	"ds":              0,
	"8svx":            0,
	"16sv":            0,
	"simpler":         0,
}

// canonicalFormat collapses CLI aliases to the encoder's primary format name.
func canonicalFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "sp404mk2":
		return "sp404"
	case "nnxt":
		return "sxt"
	case "bw":
		return "multisample"
	case "simpler":
		return "adv"
	case "txw":
		return "tx16w"
	case "ablpreset", "ablpresetbundle":
		return "move"
	case "bentokit":
		return "bento-kit"
	default:
		return strings.ToLower(strings.TrimSpace(format))
	}
}

func ExecuteConversionPipeline(cfg PipelineConfig) error {
	return runPipeline(cfg)
}

func runPipeline(cfg PipelineConfig) error {
	stat, _ := os.Stdin.Stat()
	if (stat.Mode() & os.ModeCharDevice) == 0 {
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, os.Stdin); err != nil {
			return fmt.Errorf("failed reading stream from stdin buffer: %w", err)
		}
		return processFileBuffer(buf.Bytes(), "stdin", cfg)
	}

	var targets []string
	if cfg.InputDir != "" {
		var err error
		targets, err = scanDirectory(cfg.InputDir, cfg.Recursive)
		if err != nil {
			return err
		}
	} else {
		targets = cfg.InputFiles
	}

	if len(targets) == 0 {
		return nil
	}

	if cfg.LibraryPath != "" {
		SetLibraryPath(cfg.LibraryPath)
	}

	numWorkers := runtime.NumCPU()
	guard := make(chan struct{}, numWorkers)
	errCh := make(chan error, len(targets))

	for _, target := range targets {
		go func(t string) {
			guard <- struct{}{}
			defer func() { <-guard }()

			data, err := os.ReadFile(t)
			if err != nil {
				errCh <- fmt.Errorf("skipping unreadable target %s: %v", t, err)
				return
			}

			err = processFileBuffer(data, t, cfg)
			if err != nil {
				errCh <- fmt.Errorf("%s: %w", filepath.Base(t), err)
				return
			}

			errCh <- nil
		}(target)
	}

	for range targets {
		if err := <-errCh; err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
	}

	return nil
}

func processFileBuffer(fileData []byte, sourcePath string, cfg PipelineConfig) error {
	cfg.Format = canonicalFormat(cfg.Format)
	ext := strings.ToLower(filepath.Ext(sourcePath))

	var slices []SliceExtraction
	var err error

	switch ext {
	case ".rex", ".rx2", ".rcy":
		sdkTempo := 0
		if cfg.Tempo > 0 {
			sdkTempo = cfg.Tempo * 1000
		}
		if cfg.NoSlices {
			loop, loopErr := RenderLoopPreview(fileData, cfg.SampleRate, sdkTempo)
			if loopErr != nil {
				return fmt.Errorf("loop render failed: %w", loopErr)
			}
			if cfg.SliceLimit > 0 && len(loop.CuePoints) > cfg.SliceLimit {
				loop.CuePoints = loop.CuePoints[:cfg.SliceLimit]
			}
			slices = []SliceExtraction{*loop}
			cfg.SliceLimit = 0 // prevent groupSlices from splitting cue points
		} else {
			slices, err = RenderSlicesPreview(fileData, cfg.SampleRate, sdkTempo, !cfg.RexSensitivity)
			if err != nil {
				return fmt.Errorf("slices render failed: %w", err)
			}
		}

	case ".ot":
		wavData, wavErr := findCompanionWAV(sourcePath)
		if wavErr != nil {
			return wavErr
		}
		slices, err = ReadOTWithWAV(fileData, wavData, cfg.SampleRate)
		if err != nil {
			return fmt.Errorf("ot read failed: %w", err)
		}

	default:
		reader := DetectReaderFor(ext, fileData)
		if reader == nil {
			return fmt.Errorf("unsupported input format: %s", ext)
		}
		if pathReader, ok := reader.(PathReader); ok {
			slices, err = pathReader.ReadPath(sourcePath, cfg.SampleRate)
		} else {
			slices, err = reader.Read(fileData, cfg.SampleRate)
		}
		if err != nil {
			return fmt.Errorf("read %s failed: %w", ext, err)
		}
	}

	if len(slices) == 0 {
		return nil
	}

	// Capture input diagnostic before pipeline transformations
	var inputDiag FileDiagnostic
	if cfg.Info || cfg.DryRun {
		inputDiag = BuildFileDiagnostic(fileData, sourcePath, cfg, slices)
	}

	if cfg.Info && !cfg.DryRun {
		PrintReport(inputDiag, cfg.JsonOutput)
		return nil
	}

	channels := slices[0].Metadata.Channels
	applyMono := cfg.Mono || cfg.Format == "pti"

	if applyMono && channels > 1 {
		for i := range slices {
			mono, err := DownmixToMono(slices[i].Interleaved, channels, cfg.MonoMode)
			if err != nil {
				return err
			}
			slices[i].Interleaved = mono
			slices[i].TotalFrames = len(mono)
			slices[i].Metadata.Channels = 1
		}
	}

	var chunks []SliceExtraction
	sliceLimit := cfg.SliceLimit
	maxSlices := deviceMaxSlices[cfg.Format]
	if maxSlices > 0 {
		if sliceLimit == 0 || sliceLimit > maxSlices {
			sliceLimit = maxSlices
		}
	}
	if sliceLimit > 0 {
		chunks = groupSlices(slices, sliceLimit, cfg.NormalizeSplits)
	} else {
		chunks = buildSingleOutput(slices)
	}

	// Apply format-specific forced specs
	for i := range chunks {
		switch cfg.Format {
		case "pti":
			if err := ForcePTISpec(&chunks[i]); err != nil {
				return err
			}
		case "ot":
			if err := ForceOTSpec(&chunks[i]); err != nil {
				return err
			}
		case "aif", "aiff", "aif-op1", "caf":
			if err := Force44100Spec(&chunks[i]); err != nil {
				return err
			}
		case "dt2pst":
			if err := Force48kSpec(&chunks[i]); err != nil {
				return err
			}
		case "eldrum":
			if err := ForceELDrumSpec(&chunks[i]); err != nil {
				return err
			}
		case "deluge":
			if err := ForceDelugeSpec(&chunks[i]); err != nil {
				return err
			}
		case "blackbox", "bento", "bento-kit":
			if err := ForceBlackboxSpec(&chunks[i]); err != nil {
				return err
			}
		case "move":
			if err := ForceMoveSpec(&chunks[i]); err != nil {
				return err
			}
		default:
			targetSR := cfg.SampleRate
			if targetSR <= 0 {
				targetSR = chunks[i].Metadata.SampleRate
			}
			if targetSR > 0 && chunks[i].Metadata.SampleRate != targetSR {
				if err := ForceSampleRate(&chunks[i], targetSR); err != nil {
					return err
				}
			}
		}
	}

	if cfg.DryRun {
		plan := BuildOutputPlan(sourcePath, cfg, chunks)
		report := DryRunReport{
			Input:      inputDiag,
			OutputPlan: plan,
		}
		PrintReport(report, cfg.JsonOutput)
		return nil
	}

	totalFiles := len(chunks)
	nameLimit := fileNameLimit(cfg.Format)

	// Resolve BPM prefix once per source file
	bpmPrefix := ""
	displayBPM := 0.0
	if cfg.BpmPrefix {
		if cfg.OutputFile != "" && cfg.SliceLimit <= 0 {
			fmt.Fprintf(os.Stderr, "warning: --bpm-prefix has no effect when -o is used without -l\n")
		} else {
			bpm, fromMeta := resolveBPM(chunks[0].Metadata, sourcePath, cfg.Tempo)
			bpmPrefix = formatBPMPrefix(bpm)
			displayBPM = bpm
			if fromMeta && cfg.Tempo > 0 && math.Abs(bpm-float64(cfg.Tempo)) > 0.5 {
				fmt.Fprintf(os.Stderr, "warning: --tempo %d ignored for filename prefix; using %.1f BPM from file metadata\n",
					cfg.Tempo, bpm)
			}
		}
	}

	if cfg.Category != "chirashi" && cfg.Format != "aif-op1" {
		fmt.Fprintf(os.Stderr, "warning: --category flag is only supported by 'aif-op1' format (OP-1). Ignoring value.\n")
	}

	var wg sync.WaitGroup
	errCh := make(chan error, totalFiles)

	for idx, c := range chunks {
		wg.Add(1)
		go func(idx int, c SliceExtraction) {
			defer wg.Done()

			suffix := splitSuffix(idx, totalFiles, cfg.Format, nameLimit)
			baseName := outputBaseName(sourcePath, cfg, suffix, cfg.Format, bpmPrefix)

			if err := writeOutputFiles(baseName, &c, cfg, idx, totalFiles); err != nil {
				errCh <- fmt.Errorf("failed encoding for %s: %w", baseName, err)
				return
			}

			if !cfg.Quiet {
				bpmDisplay := displayBPM
				if bpmDisplay <= 0 {
					if c.Metadata.OriginalTempo > 0 {
						bpmDisplay = c.Metadata.OriginalTempo
					} else if c.Metadata.Tempo > 0 {
						bpmDisplay = c.Metadata.Tempo
					}
				}
				fmt.Printf("Converting: %s -> %s | Slices: %d | Channels: %d | Rate: %dHz | Tempo: %.1f BPM\n",
					filepath.Base(sourcePath), filepath.Base(baseName), len(c.CuePoints),
					c.Metadata.Channels, c.Metadata.SampleRate, bpmDisplay)
			}
		}(idx, c)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		return err
	}

	return nil
}

func writeOutputFiles(basePath string, extraction *SliceExtraction, cfg PipelineConfig, idx, totalFiles int) error {
	payloadName := filepath.Base(basePath)
	switch cfg.Format {
	case "wav":
		path := basePath + ".wav"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return EncodeWavContainer(f, extraction, cfg.BitRate)

	case "pti":
		path := basePath + ".pti"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return EncodePTI(f, extraction, payloadName)

	case "ot":
		wavPath := basePath + ".wav"
		otPath := basePath + ".ot"
		outDir := filepath.Dir(wavPath)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		fw, err := os.Create(wavPath)
		if err != nil {
			return err
		}
		bitRate := cfg.BitRate
		if bitRate > 0 && bitRate < 16 {
			bitRate = 16
		}
		if err := EncodeWavContainer(fw, extraction, bitRate); err != nil {
			fw.Close()
			return err
		}
		fw.Close()

		bpm := extraction.Metadata.OriginalTempo
		if bpm == 0 {
			bpm = extraction.Metadata.Tempo
		}
		fo, err := os.Create(otPath)
		if err != nil {
			return err
		}
		defer fo.Close()
		return EncodeOT(fo, extraction, bpm)

	case "aif":
		path := basePath + ".aif"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return EncodeAIFF(f, extraction)

	case "aiff":
		path := basePath + ".aiff"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return EncodeAIFF(f, extraction)

	case "aif-op1":
		path := basePath + ".aif"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		sanCategory := SanitizeCategory(cfg.Category)
		return EncodeOP1AIF(f, extraction, payloadName, sanCategory)

	case "8svx":
		path := basePath + ".8svx"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return Encode8SVX(f, extraction)

	case "16sv":
		path := basePath + ".16sv"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return Encode16SV(f, extraction)

	case "tx16w", "txw":
		path := basePath + ".txw"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return EncodeTX16W(f, extraction)

	case "caf":
		path := basePath + ".caf"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return EncodeCAF(f, extraction)

	case "xy":
		path := basePath + ".preset.zip"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return EncodeXYPreset(f, extraction)

	case "move":
		path := basePath + ".ablpresetbundle"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		name := filepath.Base(basePath)
		return EncodeMoveBundle(f, extraction, name)

	case "multisample", "bw":
		path := basePath + ".multisample"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		name := filepath.Base(basePath)
		return EncodeMultisample(f, extraction, name, cfg.Category, cfg.BitRate)

	case "sp404", "sp404mk2":
		name := filepath.Base(basePath)
		return EncodeSP404(basePath, extraction, name, cfg.BitRate)

	case "pgm":
		path := basePath + ".pgm"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		name := filepath.Base(basePath)
		return EncodePGM(f, extraction, name)

	case "sxt", "nnxt":
		path := basePath + ".sxt"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		name := filepath.Base(basePath)
		return EncodeSXT(f, extraction, name)

	case "el":
		wavPath := basePath + ".wav"
		txtPath := basePath + "_slices.txt"
		outDir := filepath.Dir(wavPath)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		fw, err := os.Create(wavPath)
		if err != nil {
			return err
		}
		if err := EncodeWavContainer(fw, extraction, cfg.BitRate); err != nil {
			fw.Close()
			return err
		}
		fw.Close()

		ft, err := os.Create(txtPath)
		if err != nil {
			return err
		}
		defer ft.Close()
		return EncodeEL(ft, extraction, payloadName, filepath.Base(wavPath))

	case "dt2pst":
		path := basePath + ".dt2pst"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		name := filepath.Base(basePath)
		return EncodeDT2Preset(f, extraction, name)

	case "xrni":
		path := basePath + ".xrni"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		name := filepath.Base(basePath)
		return EncodeXRNI(f, extraction, name)

	case "simpler":
		cfg.Format = "adv"
		fallthrough
	case "adv", "als":
		isALS := cfg.Format == "als"

		baseDir := filepath.Dir(basePath)
		baseName := filepath.Base(basePath)

		wavDir := filepath.Join(baseDir, "Samples", "Imported")
		_ = os.MkdirAll(wavDir, 0o755)

		wavName := baseName + ".wav"
		relPath := filepath.ToSlash(filepath.Join("Samples", "Imported", wavName))

		wavPath := filepath.Join(wavDir, wavName)
		fw, err := os.Create(wavPath)
		if err != nil {
			return err
		}
		if err := EncodeWavContainer(fw, extraction, cfg.BitRate); err != nil {
			fw.Close()
			return err
		}
		fw.Close()

		metaPath := basePath + ".adv"
		if isALS {
			metaPath = basePath + ".als"
		}
		fm, err := os.Create(metaPath)
		if err != nil {
			return err
		}
		defer fm.Close()

		if isALS {
			return EncodeSimplerALS(fm, extraction, relPath)
		}
		return EncodeSimplerADV(fm, extraction, relPath)

	case "rx2":
		path := basePath + ".rx2"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		data, err := EncodeREX2(extraction, cfg.Tempo)
		if err != nil {
			return err
		}
		return os.WriteFile(path, data, 0o644)

	case "sfz":
		wavPath := basePath + ".wav"
		sfzPath := basePath + ".sfz"
		outDir := filepath.Dir(wavPath)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		fw, err := os.Create(wavPath)
		if err != nil {
			return err
		}
		// Write plain WAV without internal markers (SFZ handles the slicing)
		extCopy := *extraction
		extCopy.CuePoints = nil
		if err := EncodeWavContainer(fw, &extCopy, cfg.BitRate); err != nil {
			fw.Close()
			return err
		}
		fw.Close()

		fs, err := os.Create(sfzPath)
		if err != nil {
			return err
		}
		defer fs.Close()
		relWav := filepath.Base(wavPath)
		return EncodeSFZ(fs, extraction, relWav)

	case "ds":
		wavPath := basePath + ".wav"
		dsPath := basePath + ".dspreset"
		outDir := filepath.Dir(wavPath)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		fw, err := os.Create(wavPath)
		if err != nil {
			return err
		}
		extCopy := *extraction
		extCopy.CuePoints = nil
		if err := EncodeWavContainer(fw, &extCopy, cfg.BitRate); err != nil {
			fw.Close()
			return err
		}
		fw.Close()

		fds, err := os.Create(dsPath)
		if err != nil {
			return err
		}
		defer fds.Close()
		relWav := filepath.Base(wavPath)
		return EncodeDecentSampler(fds, extraction, relWav)

	case "xpm":
		wavPath := basePath + ".wav"
		xpmPath := basePath + ".xpm"
		outDir := filepath.Dir(wavPath)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		fw, err := os.Create(wavPath)
		if err != nil {
			return err
		}
		extCopy := *extraction
		extCopy.CuePoints = nil
		if err := EncodeWavContainer(fw, &extCopy, cfg.BitRate); err != nil {
			fw.Close()
			return err
		}
		fw.Close()

		fx, err := os.Create(xpmPath)
		if err != nil {
			return err
		}
		defer fx.Close()
		relWav := filepath.Base(wavPath)
		progName := filepath.Base(basePath)
		return EncodeXPM(fx, extraction, relWav, progName)

	case "adg":
		slices := splitExtractionIntoSlices(extraction)

		baseDir := filepath.Dir(basePath)
		baseName := filepath.Base(basePath)
		baseNote := 36

		wavDir := filepath.Join(baseDir, "Samples", "Imported")
		_ = os.MkdirAll(wavDir, 0o755)

		samplePaths := make([]string, len(slices))
		for i, s := range slices {
			padName := fmt.Sprintf("%s_pad_%02d", baseName, i+1)
			wavName := padName + ".wav"
			relPath := filepath.ToSlash(filepath.Join("Samples", "Imported", wavName))
			samplePaths[i] = relPath

			wavPath := filepath.Join(wavDir, wavName)
			fw, err := os.Create(wavPath)
			if err != nil {
				return err
			}
			if err := EncodeWavContainer(fw, &s, cfg.BitRate); err != nil {
				fw.Close()
				return err
			}
			fw.Close()
		}

		path := basePath + ".adg"
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return EncodeDrumRackADG(f, slices, samplePaths, baseNote)

	case "eldrum":
		parentDir := filepath.Dir(basePath)
		return EncodeELDrum(parentDir, extraction, filepath.Base(basePath))

	case "deluge":
		parentDir := filepath.Dir(basePath)
		return EncodeDelugeKit(parentDir, extraction, filepath.Base(basePath))

	case "blackbox":
		parentDir := filepath.Dir(basePath)
		return EncodeBlackboxPatch(parentDir, extraction, filepath.Base(basePath))

	case "bento":
		parentDir := filepath.Dir(basePath)
		return EncodeBentoPatch(parentDir, extraction, filepath.Base(basePath))

	case "bento-kit":
		parentDir := filepath.Dir(basePath)
		return EncodeBentoKit(parentDir, extraction, filepath.Base(basePath))

	default:
		path := basePath + ".wav"
		outDir := filepath.Dir(path)
		if outDir != "." && outDir != "" {
			_ = os.MkdirAll(outDir, 0o755)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return EncodeWavContainer(f, extraction, cfg.BitRate)
	}
}

// extractBPMFromName searches for BPM information in a base filename
// (without extension). Returns 0 if no BPM found.
//
// Priority:
//  1. Explicit "NNN bpm" / "NNN.bpm" keyword pattern anywhere in name
//  2. 3-digit numeric prefix (common in sample packs like "120Stereo")
func extractBPMFromName(name string) float64 {
	lower := strings.ToLower(name)

	// Pattern 1: digits preceding "bpm" keyword, with word boundary before
	bpmIdx := strings.Index(lower, "bpm")
	if bpmIdx > 0 {
		end := bpmIdx
		start := end
		decimalOK := true
		for start > 0 {
			c := lower[start-1]
			if c >= '0' && c <= '9' {
				start--
			} else if c == '.' && decimalOK {
				start--
				decimalOK = false
			} else {
				break
			}
		}
		if start < end {
			sepOK := start == 0
			if !sepOK {
				c := lower[start-1]
				sepOK = c == '_' || c == '-' || c == ' ' || c == '('
			}
			if sepOK {
				if bpm, err := strconv.ParseFloat(lower[start:end], 64); err == nil && bpm >= 30 && bpm <= 500 {
					return bpm
				}
			}
		}
	}

	// Pattern 2: 3-digit numeric prefix (e.g., "120Stereo", "100HasCreatorInfo")
	if len(name) >= 3 {
		c0, c1, c2 := name[0], name[1], name[2]
		if c0 >= '0' && c0 <= '9' && c1 >= '0' && c1 <= '9' && c2 >= '0' && c2 <= '9' {
			if bpm, err := strconv.Atoi(string(name[:3])); err == nil && bpm >= 30 && bpm <= 500 {
				if len(name) == 3 || name[3] < '0' || name[3] > '9' {
					return float64(bpm)
				}
			}
		}
	}

	return 0
}

func formatBPMPrefix(bpm float64) string {
	if bpm <= 0 {
		return ""
	}
	s := fmt.Sprintf("%.1f", bpm)
	s = strings.TrimSuffix(s, ".0")
	return s + "-"
}

// resolveBPM determines the best BPM value for filename prefixing.
// Returns the BPM and whether it came from file metadata.
//
// Priority:
//  1. metadata.OriginalTempo
//  2. metadata.Tempo
//  3. filename patterns (extractBPMFromName)
//  4. --tempo CLI override
//  5. 0 (no BPM available)
func resolveBPM(meta RexMetadata, sourceName string, tempoOverride int) (float64, bool) {
	if meta.OriginalTempo > 0 {
		return meta.OriginalTempo, true
	}
	if meta.Tempo > 0 {
		return meta.Tempo, true
	}
	baseName := strings.TrimSuffix(filepath.Base(sourceName), filepath.Ext(sourceName))
	if bpm := extractBPMFromName(baseName); bpm > 0 {
		return bpm, false
	}
	if tempoOverride > 0 {
		return float64(tempoOverride), false
	}
	return 0, false
}

func fileNameLimit(format string) int {
	switch format {
	case "dt2pst":
		return 12
	case "aif", "aiff", "aif-op1":
		return 8
	case "pti", "xrni":
		return 31
	case "eldrum":
		return eldrumNameLimit
	case "deluge":
		return delugeNameLimit
	case "blackbox":
		return blackboxNameLimit
	case "bento", "bento-kit":
		return bentoNameLimit
	default:
		return 255
	}
}

// sanitizeOutputName applies the format's naming rules. Bento folders are the
// device-visible patch label, so they keep spaces and drop periods instead of
// collapsing to underscore-separated slugs like the other formats.
func sanitizeOutputName(name, format string, limit int) string {
	switch format {
	case "bento", "bento-kit":
		return sanitizeBentoName(name, limit)
	default:
		return sanitizeName(name, limit)
	}
}

func sanitizeName(name string, limit int) string {
	sanitized := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == ' ' || c == '-' || c == '_' || c == '+' || c == '@' {
			sanitized = append(sanitized, c)
		} else {
			sanitized = append(sanitized, '_')
		}
	}
	result := string(sanitized)
	for strings.Contains(result, "__") {
		result = strings.ReplaceAll(result, "__", "_")
	}
	result = strings.Trim(result, "_ ")
	result = strings.ReplaceAll(result, " ", "_")
	for strings.Contains(result, "__") {
		result = strings.ReplaceAll(result, "__", "_")
	}
	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	if result == "" {
		result = "output"
	}
	return result
}

func SanitizeCategory(name string) string {
	sanitized := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			sanitized = append(sanitized, c)
		} else if c == ' ' {
			sanitized = append(sanitized, '_')
		} else {
			sanitized = append(sanitized, '_')
		}
	}
	result := string(sanitized)
	if len(result) > 10 {
		result = result[:10]
	}
	result = strings.Trim(result, "_")
	if result == "" {
		result = "chirashi"
	}
	return result
}

func splitSuffix(idx, totalFiles int, format string, _ int) string {
	if totalFiles <= 1 {
		return ""
	}
	switch format {
	case "dt2pst", "aif-op1":
		return fmt.Sprintf("_%d", idx+1)
	default:
		return fmt.Sprintf("_%02d", idx+1)
	}
}

func outputBaseName(sourcePath string, cfg PipelineConfig, suffix, format, bpmPrefix string) string {
	if cfg.OutputFile != "" && cfg.SliceLimit <= 0 && suffix == "" {
		// User explicitly specified the output path AND no chunking.
		// Use it as-is (no sanitization, no suffix, no BPM prefix).
		// BPM prefix is silently skipped here — warn was already printed.
		return strings.TrimSuffix(cfg.OutputFile, filepath.Ext(cfg.OutputFile))
	}

	if cfg.OutputFile != "" {
		// Chunking requested (explicitly with -l, or implicitly because the
		// device limit split the input): treat the path as a base name
		// pattern and append chunk suffixes (_01, _02, ...). Strip extension
		// so writeOutputFiles can add the format-specific extension.
		baseName := strings.TrimSuffix(cfg.OutputFile, filepath.Ext(cfg.OutputFile))
		nameLimit := fileNameLimit(format)
		dir := filepath.Dir(baseName)
		file := filepath.Base(baseName)
		if format == "bento" || format == "bento-kit" {
			file = sanitizeBentoName(file, 0)
		}
		needed := len(bpmPrefix) + len(file) + len(suffix)
		if nameLimit > 0 && needed > nameLimit {
			avail := nameLimit - len(bpmPrefix) - len(suffix)
			if avail < 0 {
				avail = 0
			}
			if len(file) > avail {
				file = file[:avail]
			}
		}
		return filepath.Join(dir, bpmPrefix+file+suffix)
	}

	if sourcePath == "stdin" {
		baseName := bpmPrefix + "output"
		nameLimit := fileNameLimit(format)
		baseName = sanitizeOutputName(baseName+suffix, format, nameLimit)
		if cfg.OutputDir != "" {
			return filepath.Join(cfg.OutputDir, baseName)
		}
		return baseName
	}

	baseName := strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath))

	nameLimit := fileNameLimit(format)
	suffixed := bpmPrefix + sanitizeOutputName(baseName, format, nameLimit-len(suffix)-len(bpmPrefix))
	if suffix != "" {
		suffixed += suffix
	}

	if cfg.OutputDir != "" {
		if cfg.Preserve && cfg.InputDir != "" {
			relDir, err := filepath.Rel(cfg.InputDir, filepath.Dir(sourcePath))
			if err == nil && relDir != "." && relDir != "" {
				return filepath.Join(cfg.OutputDir, relDir, suffixed)
			}
		}
		return filepath.Join(cfg.OutputDir, suffixed)
	}
	return suffixed
}

func groupSlices(slices []SliceExtraction, maxSlices int, normalize bool) []SliceExtraction {
	total := len(slices)
	if total == 0 || maxSlices <= 0 {
		return buildSingleOutput(slices)
	}

	var groupSizes []int
	if normalize && maxSlices > 1 && total > maxSlices {
		numFiles := int(math.Ceil(float64(total) / float64(maxSlices)))
		baseSize := total / numFiles
		remainder := total % numFiles
		for i := 0; i < numFiles; i++ {
			size := baseSize
			if i < remainder {
				size++
			}
			groupSizes = append(groupSizes, size)
		}
	} else {
		remaining := total
		for remaining > 0 {
			take := maxSlices
			if remaining < maxSlices {
				take = remaining
			}
			groupSizes = append(groupSizes, take)
			remaining -= take
		}
	}

	ch := slices[0].Metadata.Channels
	var results []SliceExtraction
	sliceIdx := 0

	for _, size := range groupSizes {
		if sliceIdx+size > total {
			size = total - sliceIdx
		}

		totalFrames := 0
		for j := 0; j < size; j++ {
			totalFrames += slices[sliceIdx+j].TotalFrames
		}

		pcm := make([]float32, totalFrames*ch)
		offset := 0
		for j := 0; j < size; j++ {
			s := slices[sliceIdx+j]
			copy(pcm[offset:offset+len(s.Interleaved)], s.Interleaved)
			offset += len(s.Interleaved)
		}

		cues := make([]WavCueMarker, size)
		frameOffset := 0
		for j := 0; j < size; j++ {
			cues[j] = WavCueMarker{
				SliceID:  j,
				Position: uint32(frameOffset),
				Label:    fmt.Sprintf("Slice %02d", sliceIdx+j+1),
			}
			frameOffset += slices[sliceIdx+j].TotalFrames
		}

		results = append(results, SliceExtraction{
			Metadata:    slices[0].Metadata,
			CuePoints:   cues,
			Interleaved: pcm,
			TotalFrames: totalFrames,
		})

		sliceIdx += size
	}

	return results
}

func buildSingleOutput(slices []SliceExtraction) []SliceExtraction {
	if len(slices) == 0 {
		return nil
	}
	if len(slices) == 1 {
		return slices
	}

	ch := slices[0].Metadata.Channels
	totalFrames := 0
	for _, s := range slices {
		totalFrames += s.TotalFrames
	}

	pcm := make([]float32, totalFrames*ch)
	cues := make([]WavCueMarker, len(slices))
	frameOffset := 0

	for i, s := range slices {
		copy(pcm[frameOffset*ch:], s.Interleaved)
		cues[i] = WavCueMarker{
			SliceID:  i,
			Position: uint32(frameOffset),
			Label:    fmt.Sprintf("Slice %02d", i+1),
		}
		frameOffset += s.TotalFrames
	}

	return []SliceExtraction{
		{
			Metadata:    slices[0].Metadata,
			CuePoints:   cues,
			Interleaved: pcm,
			TotalFrames: totalFrames,
		},
	}
}

var inputExtensions = []string{".rex", ".rx2", ".rcy", ".xrni", ".als", ".adv", ".adg", ".wav", ".aif", ".aiff", ".caf", ".pti", ".ot", ".xy", ".dt2pst", ".multisample", ".pgm", ".sxt", ".mod", ".8svx", ".16sv", ".iff", ".txw", ".eldrum", ".xml", ".xpm", ".w01", ".w02", ".w03", ".w04", ".w05", ".w06", ".w07", ".w08", ".w09", ".w10", ".w11", ".w12", ".w13", ".w14", ".w15", ".w16", ".w17", ".w18", ".w19", ".w20", ".w21", ".w22", ".w23", ".w24", ".w25", ".w26", ".w27", ".w28", ".w29", ".w30", ".w31", ".w32"}

func isSupportedInput(ext string) bool {
	ext = strings.ToLower(ext)
	for _, e := range inputExtensions {
		if ext == e {
			return true
		}
	}
	return false
}

func scanDirectory(dir string, recursive bool) ([]string, error) {
	var matches []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !recursive && info.IsDir() && path != dir {
			return filepath.SkipDir
		}
		if !info.IsDir() && isSupportedInput(filepath.Ext(path)) {
			matches = append(matches, path)
		}
		return nil
	})
	return matches, err
}

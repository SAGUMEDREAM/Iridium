package cuauto

import (
	"context"
	"fmt"
	"time"
)

// Run executes the closed observe -> decide -> act loop for task using cfg and backend.
func Run(ctx context.Context, cfg Config, task Task, backend Backend) (Result, error) {
	c, err := cfg.Normalized()
	if err != nil {
		return Result{Status: "error", Summary: err.Error()}, err
	}
	t, err := task.validate()
	if err != nil {
		return Result{Status: "error", Engine: c.Engine, Model: c.Model, Summary: err.Error()}, err
	}
	if backend == nil {
		return Result{Status: "error", Engine: c.Engine, Model: c.Model, Summary: "nil backend"}, fmt.Errorf("cuauto: nil backend")
	}

	var eng Engine
	if c.Engine == EngineJev {
		eng, err = NewJevEngine(c)
	} else {
		eng, err = NewVLMEngine(c)
	}
	if err != nil {
		return Result{Status: "error", Engine: c.Engine, Model: c.Model, Summary: err.Error()}, err
	}

	res := Result{
		Engine: c.Engine,
		Model:  c.Model,
	}
	startAll := time.Now()

	frame, err := backend.Shot(ctx, t.Window)
	if err != nil {
		res.Status = "error"
		res.Summary = fmt.Sprintf("initial shot failed: %v", err)
		res.TotalMS = time.Since(startAll).Milliseconds()
		return res, err
	}

	zoomFn := func(zctx context.Context, zone string) (Frame, error) {
		return backend.Zoom(zctx, zone)
	}

	noChangeStreak := 0
	for step := 1; step <= t.MaxSteps; step++ {
		if ctx.Err() != nil {
			res.Status = "error"
			res.Summary = ctx.Err().Error()
			res.FinalJPEG = frame.RawJPEG
			res.TotalMS = time.Since(startAll).Milliseconds()
			return res, ctx.Err()
		}

		dec, err := eng.Decide(ctx, t, frame, res.Trace, zoomFn)
		if err != nil {
			res.Status = "error"
			res.Summary = fmt.Sprintf("step %d decide failed: %v", step, err)
			res.FinalJPEG = frame.RawJPEG
			res.TotalMS = time.Since(startAll).Milliseconds()
			return res, err
		}
		res.ModelMS += dec.ModelMS
		res.TotalCost += dec.CostUSD
		res.Steps = step

		if dec.StopHit {
			res.Trace = append(res.Trace, StepTrace{
				Step:       step,
				Action:     "stop",
				ModelMS:    dec.ModelMS,
				CostUSD:    dec.CostUSD,
				Confidence: dec.StopScore,
				Note:       dec.StopReason,
			})
			res.Status = "stopped"
			res.Summary = dec.StopReason
			res.FinalJPEG = frame.RawJPEG
			res.TotalMS = time.Since(startAll).Milliseconds()
			return res, nil
		}
		if dec.AcceptHit {
			res.Trace = append(res.Trace, StepTrace{
				Step:       step,
				Action:     "done",
				ModelMS:    dec.ModelMS,
				CostUSD:    dec.CostUSD,
				Confidence: dec.AcceptProb,
				Note:       dec.Summary,
			})
			res.Status = "accepted"
			res.Summary = dec.Summary
			res.FinalJPEG = frame.RawJPEG
			res.TotalMS = time.Since(startAll).Milliseconds()
			return res, nil
		}

		// Execute the decided action.
		tAct := time.Now()
		var nextFrame Frame
		if dec.Action.Kind == "zoom" && dec.Action.Zone != "" {
			nextFrame, err = backend.Zoom(ctx, dec.Action.Zone)
		} else {
			nextFrame, err = backend.Execute(ctx, t.Window, dec.Action)
		}
		actMS := time.Since(tAct).Milliseconds()
		if err != nil {
			res.Trace = append(res.Trace, StepTrace{
				Step:       step,
				Action:     dec.Action.Describe(),
				ModelMS:    dec.ModelMS,
				ActMS:      actMS,
				CostUSD:    dec.CostUSD,
				Confidence: dec.Confidence,
				Refined:    dec.Refined,
				Note:       "exec error: " + err.Error(),
			})
			res.Status = "error"
			res.Summary = fmt.Sprintf("step %d execute failed: %v", step, err)
			res.FinalJPEG = frame.RawJPEG
			res.TotalMS = time.Since(startAll).Milliseconds()
			return res, err
		}

		res.Trace = append(res.Trace, StepTrace{
			Step:       step,
			Action:     dec.Action.Describe(),
			ModelMS:    dec.ModelMS,
			ActMS:      actMS,
			CostUSD:    dec.CostUSD,
			Confidence: dec.Confidence,
			Refined:    dec.Refined,
			Changed:    nextFrame.Changed,
			Note:       dec.Action.Reason,
		})

		frame = nextFrame
		if frame.Changed != nil && !*frame.Changed && dec.Action.Kind != "zoom" && dec.Action.Kind != "wait" {
			noChangeStreak++
			if noChangeStreak >= 3 {
				res.Status = "uncertain"
				res.Summary = "3 consecutive actions produced no visible screen change"
				res.FinalJPEG = frame.RawJPEG
				res.TotalMS = time.Since(startAll).Milliseconds()
				return res, nil
			}
		} else {
			noChangeStreak = 0
		}
	}

	// Final verification pass after last step if we still haven't checked accept/stop on the final frame.
	dec, err := eng.Decide(ctx, t, frame, res.Trace, zoomFn)
	if err == nil {
		res.ModelMS += dec.ModelMS
		res.TotalCost += dec.CostUSD
		if dec.StopHit {
			res.Status = "stopped"
			res.Summary = dec.StopReason
		} else if dec.AcceptHit {
			res.Status = "accepted"
			res.Summary = dec.Summary
		} else {
			res.Status = "max_steps"
			res.Summary = fmt.Sprintf("reached max_steps (%d) without satisfying accept boundary", t.MaxSteps)
		}
	} else {
		res.Status = "max_steps"
		res.Summary = fmt.Sprintf("reached max_steps (%d)", t.MaxSteps)
	}
	res.FinalJPEG = frame.RawJPEG
	res.TotalMS = time.Since(startAll).Milliseconds()
	return res, nil
}

package main

import (
	"sort"
)

type SpeedAgg struct {
	Key        string
	Provider   string
	Model      string
	Label      string
	PromptName string
	TTFTMs     float64
	TPS        float64
	LatencyMs  float64
	Runs       int
}

type SpeedSummary struct {
	Key      string
	Provider string
	Model    string
	Label    string
	ShortTPS float64
	MediumTPS float64
	LongTPS  float64
	ShortTTFT float64
}

func parseSpeedAggs(rows []jsonlRow) []SpeedAgg {
	type acc struct {
		ttft, tps, lat float64
		n              int
		key, prov, model, prompt, label string
	}
	buckets := map[string]*acc{}

	for _, r := range rows {
		if metaType(r) == "summary" {
			continue
		}
		prompt, _ := r.Meta["prompt_name"].(string)
		if prompt == "" {
			continue
		}
		k := entityKey(r.Provider, r.Model) + "/" + prompt
		b, ok := buckets[k]
		if !ok {
			b = &acc{
				key:    entityKey(r.Provider, r.Model),
				prov:   r.Provider,
				model:  r.Model,
				prompt: prompt,
				label:  displayLabel(r.Provider, r.Model),
			}
			buckets[k] = b
		}
		b.ttft += metricFloat(r.Metrics, "ttft_ms")
		b.tps += metricFloat(r.Metrics, "tps")
		b.lat += metricFloat(r.Metrics, "total_latency_ms")
		b.n++
	}

	var out []SpeedAgg
	for _, b := range buckets {
		if b.n == 0 {
			continue
		}
		n := float64(b.n)
		out = append(out, SpeedAgg{
			Key:        b.key,
			Provider:   b.prov,
			Model:      b.model,
			Label:      b.label,
			PromptName: b.prompt,
			TTFTMs:     b.ttft / n,
			TPS:        b.tps / n,
			LatencyMs:  b.lat / n,
			Runs:       b.n,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		return out[i].PromptName < out[j].PromptName
	})
	return out
}

func speedSummaries(aggs []SpeedAgg) []SpeedSummary {
	type slot struct{ tps, ttft float64; ok bool }
	byKey := map[string]map[string]slot{}
	labels := map[string]SpeedSummary{}

	for _, a := range aggs {
		if _, ok := byKey[a.Key]; !ok {
			byKey[a.Key] = map[string]slot{}
			labels[a.Key] = SpeedSummary{
				Key: a.Key, Provider: a.Provider, Model: a.Model, Label: a.Label,
			}
		}
		byKey[a.Key][a.PromptName] = slot{a.TPS, a.TTFTMs, true}
	}

	var out []SpeedSummary
	for key, s := range labels {
		if slots, ok := byKey[key]; ok {
			if v, ok := slots["short"]; ok {
				s.ShortTPS, s.ShortTTFT = v.tps, v.ttft
			}
			if v, ok := slots["medium"]; ok {
				s.MediumTPS = v.tps
			}
			if v, ok := slots["long"]; ok {
				s.LongTPS = v.tps
			}
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ShortTPS > out[j].ShortTPS
	})
	return out
}

func speedProviders(aggs []SpeedAgg) []string {
	var ps []string
	for _, a := range aggs {
		ps = append(ps, a.Provider)
	}
	return uniqueSorted(ps)
}

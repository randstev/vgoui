package ui

import (
	"math"
	"time"
)

// The indicators of markets, for the series of a chart. Each is a pure
// function of its data: a value for each period, NaN where there are not
// yet periods enough (the warm-up) and where the data has a NaN.

// SMA is the simple moving average of the last n values
func SMA(values []float64, n int) []float64 {
	out := nans(len(values))
	if n < 1 {
		return out
	}
	sum, bad := 0.0, 0 // of the window; how many NaN in it
	for i, v := range values {
		if isBad(v) {
			bad++
		} else {
			sum += v
		}
		if i >= n {
			if old := values[i-n]; isBad(old) {
				bad--
			} else {
				sum -= old
			}
		}
		if i >= n-1 && bad == 0 {
			out[i] = sum / float64(n)
		}
		if bad == 0 && i >= n-1 && i%1024 == 0 { // the rounding does not pile up
			sum = 0
			for _, x := range values[i-n+1 : i+1] {
				sum += x
			}
			out[i] = sum / float64(n)
		}
	}
	return out
}

// EMA is the exponential moving average of n periods (k = 2/(n+1)), from
// the SMA of the first n values; a NaN gives a NaN and is passed over
func EMA(values []float64, n int) []float64 { return ema(values, n, 2/float64(n+1)) }

// ema is a moving average of the weight k for the new value, from the
// mean of the first n values that are not NaN
func ema(values []float64, n int, k float64) []float64 {
	out := nans(len(values))
	if n < 1 {
		return out
	}
	have, sum, e := 0, 0.0, 0.0
	for i, v := range values {
		if isBad(v) {
			continue
		}
		if have < n {
			sum += v
			have++
			if have == n {
				e = sum / float64(n)
				out[i] = e
			}
			continue
		}
		e += k * (v - e)
		out[i] = e
	}
	return out
}

// WMA is the weighted moving average of the last n values: the last
// counts n times, the one before n-1 times...
func WMA(values []float64, n int) []float64 {
	out := nans(len(values))
	if n < 1 {
		return out
	}
	den := float64(n*(n+1)) / 2
outer:
	for i := n - 1; i < len(values); i++ {
		s := 0.0
		for j := 0; j < n; j++ {
			v := values[i-j]
			if isBad(v) {
				continue outer
			}
			s += v * float64(n-j)
		}
		out[i] = s / den
	}
	return out
}

// Bollinger are the bands of k standard deviations (of the population)
// about the SMA of n values: usually n 20, k 2
func Bollinger(values []float64, n int, k float64) (mid, lower, upper []float64) {
	mid = SMA(values, n)
	lower, upper = nans(len(values)), nans(len(values))
	for i, m := range mid {
		if math.IsNaN(m) {
			continue
		}
		ss := 0.0
		for _, v := range values[i-n+1 : i+1] {
			ss += (v - m) * (v - m)
		}
		sd := math.Sqrt(ss / float64(n))
		lower[i], upper[i] = m-k*sd, m+k*sd
	}
	return
}

// RSI is the relative strength index of n periods (usually 14), 0..100,
// with Wilder's smoothing; the first value is at n
func RSI(close []float64, n int) []float64 {
	out := nans(len(close))
	if n < 1 || len(close) <= n {
		return out
	}
	gain, loss := 0.0, 0.0
	warm := 0 // the good changes of the warm-up so far; it starts again after a bad one
	rsi := func(g, l float64) float64 {
		if l == 0 {
			if g == 0 {
				return 50
			}
			return 100
		}
		return 100 - 100/(1+g/l)
	}
	for i := 1; i < len(close); i++ {
		d := close[i] - close[i-1]
		if isBad(d) {
			if warm < n { // not started: from the next good change
				warm, gain, loss = 0, 0, 0
			}
			continue // started: the averages hold
		}
		g, l := math.Max(d, 0), math.Max(-d, 0)
		if warm < n {
			gain += g / float64(n)
			loss += l / float64(n)
			if warm++; warm == n {
				out[i] = rsi(gain, loss)
			}
			continue
		}
		gain = (gain*float64(n-1) + g) / float64(n)
		loss = (loss*float64(n-1) + l) / float64(n)
		out[i] = rsi(gain, loss)
	}
	return out
}

// MACD is the difference of the EMAs of fast and slow periods (usually
// 12, 26), its EMA of signal periods (9), and the histogram between them
func MACD(close []float64, fast, slow, signal int) (line, sig, hist []float64) {
	f, s := EMA(close, fast), EMA(close, slow)
	line = make([]float64, len(close))
	for i := range line {
		line[i] = f[i] - s[i]
	}
	sig = EMA(line, signal)
	hist = make([]float64, len(close))
	for i := range hist {
		hist[i] = line[i] - sig[i]
	}
	return
}

// Stochastic is the stochastic oscillator: %K, where the close is in the
// range of the last k periods, 0..100, and %D, the SMA of d values of %K
// (usually 14 and 3)
func Stochastic(high, low, close []float64, k, d int) (pk, pd []float64) {
	n := min(len(high), len(low), len(close))
	pk = nans(n)
	if k < 1 {
		return pk, nans(n)
	}
outer:
	for i := k - 1; i < n; i++ {
		hh, ll := math.Inf(-1), math.Inf(1)
		for j := i - k + 1; j <= i; j++ {
			if isBad(high[j]) || isBad(low[j]) {
				continue outer
			}
			hh, ll = math.Max(hh, high[j]), math.Min(ll, low[j])
		}
		switch {
		case isBad(close[i]):
		case hh == ll:
			pk[i] = 50
		default:
			pk[i] = 100 * (close[i] - ll) / (hh - ll)
		}
	}
	return pk, SMA(pk, d)
}

// TrueRange is the range of each period with the gap from the last close
func TrueRange(high, low, close []float64) []float64 {
	n := min(len(high), len(low), len(close))
	out := make([]float64, n)
	for i := range out {
		out[i] = high[i] - low[i]
		if i > 0 {
			out[i] = math.Max(out[i], math.Max(math.Abs(high[i]-close[i-1]), math.Abs(low[i]-close[i-1])))
		}
	}
	return out
}

// ATR is the average true range of n periods (usually 14), with Wilder's
// smoothing; the first value is at n-1
func ATR(high, low, close []float64, n int) []float64 {
	return ema(TrueRange(high, low, close), n, 1/float64(n))
}

// VWAP is the price weighted by the volume, (high+low+close)/3, summed
// from the start; with times (seconds, as Times gives) it starts again
// each day, of the local time. Its Line with .Sessions() is broken where
// it starts again, not joined across the night by a jump.
func VWAP(times, high, low, close, volume []float64) []float64 {
	n := min(len(high), len(low), len(close), len(volume))
	out := nans(n)
	pv, vol := 0.0, 0.0
	day := -1
	for i := range n {
		if times != nil && i < len(times) {
			if d := dayOf(times[i]); d != day {
				day, pv, vol = d, 0, 0
			}
		}
		tp := (high[i] + low[i] + close[i]) / 3
		if isBad(tp) || isBad(volume[i]) {
			continue
		}
		pv += tp * volume[i]
		vol += volume[i]
		if vol > 0 {
			out[i] = pv / vol
		}
	}
	return out
}

// HeikinAshi are the candles of Heikin-Ashi: each the average of the
// period and the one before, which shows the trend with less noise
func HeikinAshi(open, high, low, close []float64) (o, h, l, c []float64) {
	n := min(len(open), len(high), len(low), len(close))
	o, h, l, c = make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	for i := range n {
		c[i] = (open[i] + high[i] + low[i] + close[i]) / 4
		if i == 0 || isBad(o[i-1]) || isBad(c[i-1]) {
			o[i] = (open[i] + close[i]) / 2
		} else {
			o[i] = (o[i-1] + c[i-1]) / 2
		}
		h[i] = math.Max(high[i], math.Max(o[i], c[i]))
		l[i] = math.Min(low[i], math.Min(o[i], c[i]))
	}
	return
}

func nans(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}

func isBad(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) }

// dayOf is the day of the local time of seconds, as a number
func dayOf(sec float64) int {
	t := time.Unix(int64(math.Floor(sec)), 0)
	return t.Year()*400 + t.YearDay()
}

// newDay tells whether the seconds b are of a later day than a
func newDay(a, b float64) bool {
	if !finite(a) || !finite(b) || math.Abs(a) > 1e15 || math.Abs(b) > 1e15 {
		return false
	}
	return dayOf(a) != dayOf(b)
}

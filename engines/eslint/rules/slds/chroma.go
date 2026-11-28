package slds

// The part of chroma-js 3.2.0 (BSD-3-Clause, licenses/LICENSE-chroma-js)
// that the SLDS rules use: chroma.valid, chroma(color).hex() and
// chroma.deltaE for string colors. A string is read by chroma's input
// detection in order of priority: CSS colors (src/io/css/css2rgb.js, which
// also reads named colors and "transparent"), named colors
// (src/io/named), and then any string of 3 to 9 characters as hex
// (src/io/hex/hex2rgb.js), which throws for strings that are not hex.

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

const (
	intOrPct   = `((?:-?\d+)|(?:-?\d+(?:\.\d+)?)%|none)`
	floatOrPct = `((?:-?(?:\d+(?:\.\d*)?|\.\d+)%?)|none)`
	pct        = `((?:-?(?:\d+(?:\.\d*)?|\.\d+)%)|none)`
	reS        = `\s*`
	sep        = `\s+`
	comma      = `\s*,\s*`
	angle      = `((?:-?(?:\d+(?:\.\d*)?|\.\d+)(?:deg)?)|none)`
	alpha      = `\s*(?:\/\s*((?:[01]|[01]?\.\d+)|\d+(?:\.\d+)?%))?`
)

var (
	reRGB         = regexp.MustCompile(`^rgba?\(` + reS + intOrPct + sep + intOrPct + sep + intOrPct + alpha + `\)$`)
	reRGBLegacy   = regexp.MustCompile(`^rgb\(` + reS + intOrPct + comma + intOrPct + comma + intOrPct + reS + `\)$`)
	reRGBALegacy  = regexp.MustCompile(`^rgba\(` + reS + intOrPct + comma + intOrPct + comma + intOrPct + comma + floatOrPct + reS + `\)$`)
	reHSL         = regexp.MustCompile(`^hsla?\(` + reS + angle + sep + pct + sep + pct + alpha + `\)$`)
	reHSLLegacy   = regexp.MustCompile(`^hsl?\(` + reS + angle + comma + pct + comma + pct + reS + `\)$`)
	reHSLALegacy  = regexp.MustCompile(`^hsla\(\s*(-?\d+(?:\.\d+)?),\s*(-?\d+(?:\.\d+)?)%\s*,\s*(-?\d+(?:\.\d+)?)%\s*,\s*([01]|[01]?\.\d+)\)$`)
	reLab         = regexp.MustCompile(`^lab\(` + reS + floatOrPct + sep + floatOrPct + sep + floatOrPct + alpha + `\)$`)
	reLch         = regexp.MustCompile(`^lch\(` + reS + floatOrPct + sep + floatOrPct + sep + angle + alpha + `\)$`)
	reOklab       = regexp.MustCompile(`^oklab\(` + reS + floatOrPct + sep + floatOrPct + sep + floatOrPct + alpha + `\)$`)
	reOklch       = regexp.MustCompile(`^oklch\(` + reS + floatOrPct + sep + floatOrPct + sep + angle + alpha + `\)$`)
	reHex         = regexp.MustCompile(`^#?([A-Fa-f0-9]{6}|[A-Fa-f0-9]{3})$`)
	reHexA        = regexp.MustCompile(`^#?([A-Fa-f0-9]{8}|[A-Fa-f0-9]{4})$`)
	reCSSAnyMatch = []*regexp.Regexp{reRGB, reHSL, reLab, reLch, reOklab, reOklch, reRGBLegacy, reRGBALegacy, reHSLLegacy, reHSLALegacy}
)

// color is a chroma Color: red, green and blue clipped to [0, 255] and alpha
// clipped to [0, 1].
type color [4]float64

// parseColor reads a string as chroma(s) does, or reports false where
// chroma throws.
func parseColor(s string) (color, bool) {
	var rgba []float64
	var ok bool
	switch {
	case css2rgbTest(s):
		rgba, ok = css2rgb(s)
	case isNamedColor(strings.ToLower(s)):
		rgba, ok = hex2rgb(w3cx11[strings.ToLower(s)])
	case utf16Length(s) >= 3 && utf16Length(s) <= 9:
		rgba, ok = hex2rgb(s)
	}
	if !ok || len(rgba) < 3 {
		return color{}, false
	}
	var c color
	for i := 0; i < 3; i++ {
		c[i] = limit(rgba[i], 0, 255)
	}
	c[3] = 1
	if len(rgba) > 3 {
		c[3] = limit(rgba[3], 0, 1)
	}
	return c, true
}

func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func isNamedColor(name string) bool {
	_, ok := w3cx11[name]
	return ok
}

// isValidColor is chroma.valid.
func isValidColor(s string) bool {
	_, ok := parseColor(s)
	return ok
}

// convertToHex is chroma(s).hex(), or false where chroma throws.
func convertToHex(s string) (string, bool) {
	c, ok := parseColor(s)
	if !ok {
		return "", false
	}
	return c.hex(), true
}

func limit(x, low, high float64) float64 {
	return math.Min(math.Max(low, x), high)
}

func jsRound(x float64) float64 {
	return math.Floor(x + 0.5)
}

func (c color) hex() string {
	r, g, b := int64(jsRound(c[0])), int64(jsRound(c[1])), int64(jsRound(c[2]))
	u := (r << 16) | (g << 8) | b
	str := "000000" + strconv.FormatInt(u, 16)
	str = str[len(str)-6:]
	if c[3] < 1 {
		hxa := "0" + strconv.FormatInt(int64(jsRound(c[3]*255)), 16)
		return "#" + str + hxa[len(hxa)-2:]
	}
	return "#" + str
}

func css2rgbTest(s string) bool {
	for _, re := range reCSSAnyMatch {
		if re.MatchString(s) {
			return true
		}
	}
	return s == "transparent"
}

// jsNumber is the unary + of JavaScript on a string of the regular
// expressions above.
func jsNumber(s string) float64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

func percentToAbsolute(v string, min, max float64, signed bool) float64 {
	if strings.HasSuffix(v, "%") {
		p := jsNumber(strings.TrimSuffix(v, "%")) / 100
		if signed {
			return min + (p+1)*0.5*(max-min)
		}
		return min + p*(max-min)
	}
	return jsNumber(v)
}

func noneToValue(v string, none string) string {
	if v == "none" {
		return none
	}
	return v
}

func roundRGB(rgb []float64) []float64 {
	for i := 0; i < 3 && i < len(rgb); i++ {
		rgb[i] = limit(jsRound(rgb[i]), 0, 255)
	}
	return rgb
}

func alphaOf(m []string) float64 {
	if len(m) > 4 && m[4] != "" {
		return percentToAbsolute(m[4], 0, 1, false)
	}
	return 1
}

func css2rgb(s string) ([]float64, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "transparent" {
		return []float64{0, 0, 0, 0}, true
	}
	if hex, ok := w3cx11[s]; ok {
		return hex2rgb(hex)
	}
	if m := firstMatch(s, reRGB, reRGBLegacy); m != nil {
		rgb := make([]float64, 4)
		for i := 0; i < 3; i++ {
			rgb[i] = percentToAbsolute(noneToValue(m[i+1], "0"), 0, 255, false)
		}
		roundRGB(rgb)
		rgb[3] = alphaOf(m)
		return rgb, true
	}
	if m := reRGBALegacy.FindStringSubmatch(s); m != nil {
		rgb := make([]float64, 4)
		for i := 0; i < 4; i++ {
			rgb[i] = percentToAbsolute(m[i+1], 0, 255, false)
		}
		return rgb, true
	}
	if m := firstMatch(s, reHSL, reHSLLegacy); m != nil {
		h := jsNumber(noneToValue(strings.Replace(m[1], "deg", "", 1), "0"))
		sat := percentToAbsolute(noneToValue(m[2], "0"), 0, 100, false) * 0.01
		l := percentToAbsolute(noneToValue(m[3], "0"), 0, 100, false) * 0.01
		rgb := roundRGB(hsl2rgb(h, sat, l))
		rgb[3] = alphaOf(m)
		return rgb, true
	}
	if m := reHSLALegacy.FindStringSubmatch(s); m != nil {
		rgb := hsl2rgb(jsNumber(m[1]), jsNumber(m[2])*0.01, jsNumber(m[3])*0.01)
		for i := 0; i < 3; i++ {
			rgb[i] = jsRound(rgb[i])
		}
		rgb[3] = jsNumber(m[4])
		return rgb, true
	}
	if m := reLab.FindStringSubmatch(s); m != nil {
		L := percentToAbsolute(noneToValue(m[1], "0"), 0, 100, false)
		a := percentToAbsolute(noneToValue(m[2], "0"), -125, 125, true)
		b := percentToAbsolute(noneToValue(m[3], "0"), -125, 125, true)
		rgb := roundRGB(lab2rgb(L, a, b, whitePointD50))
		rgb[3] = alphaOf(m)
		return rgb, true
	}
	if m := reLch.FindStringSubmatch(s); m != nil {
		l := percentToAbsolute(m[1], 0, 100, false)
		c := percentToAbsolute(noneToValue(m[2], "0"), 0, 150, false)
		h := jsNumber(noneToValue(strings.Replace(m[3], "deg", "", 1), "0"))
		L, a, b := lch2lab(l, c, h)
		rgb := roundRGB(lab2rgb(L, a, b, whitePointD50))
		rgb[3] = alphaOf(m)
		return rgb, true
	}
	if m := reOklab.FindStringSubmatch(s); m != nil {
		L := percentToAbsolute(noneToValue(m[1], "0"), 0, 1, false)
		a := percentToAbsolute(noneToValue(m[2], "0"), -0.4, 0.4, true)
		b := percentToAbsolute(noneToValue(m[3], "0"), -0.4, 0.4, true)
		rgb := roundRGB(oklab2rgb(L, a, b))
		rgb[3] = alphaOf(m)
		return rgb, true
	}
	if m := reOklch.FindStringSubmatch(s); m != nil {
		l := percentToAbsolute(noneToValue(m[1], "0"), 0, 1, false)
		c := percentToAbsolute(noneToValue(m[2], "0"), 0, 0.4, false)
		h := jsNumber(noneToValue(strings.Replace(m[3], "deg", "", 1), "0"))
		L, a, b := lch2lab(l, c, h)
		rgb := roundRGB(oklab2rgb(L, a, b))
		rgb[3] = alphaOf(m)
		return rgb, true
	}
	return nil, false
}

func firstMatch(s string, res ...*regexp.Regexp) []string {
	for _, re := range res {
		if m := re.FindStringSubmatch(s); m != nil {
			return m
		}
	}
	return nil
}

func hex2rgb(hex string) ([]float64, bool) {
	if reHex.MatchString(hex) {
		if len(hex) == 4 || len(hex) == 7 {
			hex = hex[1:]
		}
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		u, _ := strconv.ParseInt(hex, 16, 64)
		return []float64{float64(u >> 16), float64((u >> 8) & 0xff), float64(u & 0xff), 1}, true
	}
	if reHexA.MatchString(hex) {
		if len(hex) == 5 || len(hex) == 9 {
			hex = hex[1:]
		}
		if len(hex) == 4 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2], hex[3], hex[3]})
		}
		u, _ := strconv.ParseInt(hex, 16, 64)
		a := jsRound(float64(u&0xff)/0xff*100) / 100
		return []float64{float64((u >> 24) & 0xff), float64((u >> 16) & 0xff), float64((u >> 8) & 0xff), a}, true
	}
	return nil, false
}

func hsl2rgb(h, s, l float64) []float64 {
	var r, g, b float64
	if s == 0 {
		r, g, b = l*255, l*255, l*255
	} else {
		var t3, c [3]float64
		var t2 float64
		if l < 0.5 {
			t2 = l * (1 + s)
		} else {
			t2 = l + s - l*s
		}
		t1 := 2*l - t2
		h := h / 360
		t3[0] = h + 1.0/3
		t3[1] = h
		t3[2] = h - 1.0/3
		for i := 0; i < 3; i++ {
			if t3[i] < 0 {
				t3[i]++
			}
			if t3[i] > 1 {
				t3[i]--
			}
			switch {
			case 6*t3[i] < 1:
				c[i] = t1 + (t2-t1)*6*t3[i]
			case 2*t3[i] < 1:
				c[i] = t2
			case 3*t3[i] < 2:
				c[i] = t1 + (t2-t1)*(2.0/3-t3[i])*6
			default:
				c[i] = t1
			}
		}
		r, g, b = c[0]*255, c[1]*255, c[2]*255
	}
	return []float64{r, g, b, 1}
}

// Lab constants (src/io/lab/lab-constants.js). The white point is D65, and
// D50 while lab() and lch() CSS colors are read.

type whitePoint struct{ xn, zn float64 }

var (
	whitePointD65 = whitePoint{0.95047, 1.08883}
	whitePointD50 = whitePoint{0.96422, 0.82521}
)

const (
	labYn  = 1.0
	labKE  = 216.0 / 24389.0
	labKKE = 8.0
	labKK  = 24389.0 / 27.0
	labAs  = 0.9414285350000001
	labBs  = 1.040417467
	labCs  = 1.089532651
)

var (
	mtxRGB2XYZ  = [3][3]float64{{0.4124564390896922, 0.21267285140562253, 0.0193338955823293}, {0.357576077643909, 0.715152155287818, 0.11919202588130297}, {0.18043748326639894, 0.07217499330655958, 0.9503040785363679}}
	mtxXYZ2RGB  = [3][3]float64{{3.2404541621141045, -0.9692660305051868, 0.055643430959114726}, {-1.5371385127977166, 1.8760108454466942, -0.2040259135167538}, {-0.498531409556016, 0.041556017530349834, 1.0572251882231791}}
	mtxAdaptMa  = [3][3]float64{{0.8951, -0.7502, 0.0389}, {0.2664, 1.7135, -0.0685}, {-0.1614, 0.0367, 1.0296}}
	mtxAdaptMaI = [3][3]float64{{0.9869929054667123, 0.43230526972339456, -0.008528664575177328}, {-0.14705425642099013, 0.5183602715367776, 0.04004282165408487}, {0.15996265166373125, 0.0492912282128556, 0.9684866957875502}}
	refWhiteRGB = [3]float64{0.95047, 1, 1.08883}
)

// m[row][col] holds the constant mRC of lab-constants.js.
func mulRows(m [3][3]float64, x, y, z float64, col int) float64 {
	return x*m[0][col] + y*m[1][col] + z*m[2][col]
}

func gammaAdjustSRGB(companded float64) float64 {
	sign := sign(companded)
	companded = math.Abs(companded)
	var linear float64
	if companded <= 0.04045 {
		linear = companded / 12.92
	} else {
		linear = math.Pow((companded+0.055)/1.055, 2.4)
	}
	return linear * sign
}

func sign(x float64) float64 {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return x
}

func rgb2xyz(r, g, b float64) (float64, float64, float64) {
	r, g, b = gammaAdjustSRGB(r/255), gammaAdjustSRGB(g/255), gammaAdjustSRGB(b/255)
	wp := whitePointD65
	x := mulRows(mtxRGB2XYZ, r, g, b, 0)
	y := mulRows(mtxRGB2XYZ, r, g, b, 1)
	z := mulRows(mtxRGB2XYZ, r, g, b, 2)
	ad := mulRows(mtxAdaptMa, wp.xn, labYn, wp.zn, 0)
	bd := mulRows(mtxAdaptMa, wp.xn, labYn, wp.zn, 1)
	cd := mulRows(mtxAdaptMa, wp.xn, labYn, wp.zn, 2)
	X := mulRows(mtxAdaptMa, x, y, z, 0)
	Y := mulRows(mtxAdaptMa, x, y, z, 1)
	Z := mulRows(mtxAdaptMa, x, y, z, 2)
	X *= ad / labAs
	Y *= bd / labBs
	Z *= cd / labCs
	return mulRows(mtxAdaptMaI, X, Y, Z, 0), mulRows(mtxAdaptMaI, X, Y, Z, 1), mulRows(mtxAdaptMaI, X, Y, Z, 2)
}

func xyz2lab(x, y, z float64) (float64, float64, float64) {
	wp := whitePointD65
	f := func(t float64) float64 {
		if t > labKE {
			return math.Pow(t, 1.0/3.0)
		}
		return (labKK*t + 16.0) / 116.0
	}
	fx, fy, fz := f(x/wp.xn), f(y/labYn), f(z/wp.zn)
	return 116.0*fy - 16.0, 500.0 * (fx - fy), 200.0 * (fy - fz)
}

func (c color) lab() (float64, float64, float64) {
	return xyz2lab(rgb2xyz(c[0], c[1], c[2]))
}

func lab2rgb(L, a, b float64, wp whitePoint) []float64 {
	fy := (L + 16.0) / 116.0
	fx := 0.002*a + fy
	fz := fy - 0.005*b
	fx3, fz3 := fx*fx*fx, fz*fz*fz
	xr := (116.0*fx - 16.0) / labKK
	if fx3 > labKE {
		xr = fx3
	}
	yr := L / labKK
	if L > labKKE {
		yr = math.Pow((L+16.0)/116.0, 3.0)
	}
	zr := (116.0*fz - 16.0) / labKK
	if fz3 > labKE {
		zr = fz3
	}
	r, g, bl := xyz2rgb(xr*wp.xn, yr*labYn, zr*wp.zn, wp)
	return []float64{r, g, bl, 1}
}

func compand(linear float64) float64 {
	s := sign(linear)
	linear = math.Abs(linear)
	if linear <= 0.0031308 {
		return linear * 12.92 * s
	}
	return (1.055*math.Pow(linear, 1.0/2.4) - 0.055) * s
}

func xyz2rgb(x, y, z float64, wp whitePoint) (float64, float64, float64) {
	as := mulRows(mtxAdaptMa, wp.xn, labYn, wp.zn, 0)
	bs := mulRows(mtxAdaptMa, wp.xn, labYn, wp.zn, 1)
	cs := mulRows(mtxAdaptMa, wp.xn, labYn, wp.zn, 2)
	ad := mulRows(mtxAdaptMa, refWhiteRGB[0], refWhiteRGB[1], refWhiteRGB[2], 0)
	bd := mulRows(mtxAdaptMa, refWhiteRGB[0], refWhiteRGB[1], refWhiteRGB[2], 1)
	cd := mulRows(mtxAdaptMa, refWhiteRGB[0], refWhiteRGB[1], refWhiteRGB[2], 2)
	X1 := mulRows(mtxAdaptMa, x, y, z, 0) * (ad / as)
	Y1 := mulRows(mtxAdaptMa, x, y, z, 1) * (bd / bs)
	Z1 := mulRows(mtxAdaptMa, x, y, z, 2) * (cd / cs)
	X2 := mulRows(mtxAdaptMaI, X1, Y1, Z1, 0)
	Y2 := mulRows(mtxAdaptMaI, X1, Y1, Z1, 1)
	Z2 := mulRows(mtxAdaptMaI, X1, Y1, Z1, 2)
	r := compand(mulRows(mtxXYZ2RGB, X2, Y2, Z2, 0))
	g := compand(mulRows(mtxXYZ2RGB, X2, Y2, Z2, 1))
	b := compand(mulRows(mtxXYZ2RGB, X2, Y2, Z2, 2))
	return r * 255, g * 255, b * 255
}

func lch2lab(l, c, h float64) (float64, float64, float64) {
	if math.IsNaN(h) {
		h = 0
	}
	h = h * math.Pi / 180
	return l, math.Cos(h) * c, math.Sin(h) * c
}

func oklab2rgb(L, a, b float64) []float64 {
	lmsToXYZ := [3][3]float64{
		{1.2268798758459243, -0.5578149944602171, 0.2813910456659647},
		{-0.0405757452148008, 1.112286803280317, -0.0717110580655164},
		{-0.0763729366746601, -0.4214933324022432, 1.5869240198367816},
	}
	oklabToLMS := [3][3]float64{
		{1.0, 0.3963377773761749, 0.2158037573099136},
		{1.0, -0.1055613458156586, -0.0638541728258133},
		{1.0, -0.0894841775298119, -1.2914855480194092},
	}
	in := [3]float64{L, a, b}
	var lms, xyz [3]float64
	for i := 0; i < 3; i++ {
		sum := 0.0
		for j := 0; j < 3; j++ {
			sum += oklabToLMS[i][j] * in[j]
		}
		lms[i] = math.Pow(sum, 3)
	}
	for i := 0; i < 3; i++ {
		sum := 0.0
		for j := 0; j < 3; j++ {
			sum += lmsToXYZ[i][j] * lms[j]
		}
		xyz[i] = sum
	}
	r, g, bl := xyz2rgb(xyz[0], xyz[1], xyz[2], whitePointD65)
	return []float64{r, g, bl, 1}
}

// deltaE is chroma.deltaE(a, b) with Kl, Kc and Kh of 1 (CIEDE2000), for
// two colors that parse.
func deltaE(a, b color) float64 {
	rad2deg := func(rad float64) float64 { return (360 * rad) / (2 * math.Pi) }
	deg2rad := func(deg float64) float64 { return (2 * math.Pi * deg) / 360 }
	L1, a1, b1 := a.lab()
	L2, a2, b2 := b.lab()
	avgL := (L1 + L2) / 2
	C1 := math.Sqrt(math.Pow(a1, 2) + math.Pow(b1, 2))
	C2 := math.Sqrt(math.Pow(a2, 2) + math.Pow(b2, 2))
	avgC := (C1 + C2) / 2
	G := 0.5 * (1 - math.Sqrt(math.Pow(avgC, 7)/(math.Pow(avgC, 7)+math.Pow(25, 7))))
	a1p := a1 * (1 + G)
	a2p := a2 * (1 + G)
	C1p := math.Sqrt(math.Pow(a1p, 2) + math.Pow(b1, 2))
	C2p := math.Sqrt(math.Pow(a2p, 2) + math.Pow(b2, 2))
	avgCp := (C1p + C2p) / 2
	arctan1 := rad2deg(math.Atan2(b1, a1p))
	arctan2 := rad2deg(math.Atan2(b2, a2p))
	h1p := arctan1
	if arctan1 < 0 {
		h1p = arctan1 + 360
	}
	h2p := arctan2
	if arctan2 < 0 {
		h2p = arctan2 + 360
	}
	avgHp := (h1p + h2p) / 2
	if math.Abs(h1p-h2p) > 180 {
		avgHp = (h1p + h2p + 360) / 2
	}
	T := 1 - 0.17*math.Cos(deg2rad(avgHp-30)) + 0.24*math.Cos(deg2rad(2*avgHp)) + 0.32*math.Cos(deg2rad(3*avgHp+6)) - 0.2*math.Cos(deg2rad(4*avgHp-63))
	deltaHp := h2p - h1p
	if math.Abs(deltaHp) > 180 {
		if h2p <= h1p {
			deltaHp += 360
		} else {
			deltaHp -= 360
		}
	}
	deltaHp = 2 * math.Sqrt(C1p*C2p) * math.Sin(deg2rad(deltaHp)/2)
	deltaL := L2 - L1
	deltaCp := C2p - C1p
	sl := 1 + (0.015*math.Pow(avgL-50, 2))/math.Sqrt(20+math.Pow(avgL-50, 2))
	sc := 1 + 0.045*avgCp
	sh := 1 + 0.015*avgCp*T
	deltaTheta := 30 * math.Exp(-math.Pow((avgHp-275)/25, 2))
	Rc := 2 * math.Sqrt(math.Pow(avgCp, 7)/(math.Pow(avgCp, 7)+math.Pow(25, 7)))
	Rt := -Rc * math.Sin(2*deg2rad(deltaTheta))
	result := math.Sqrt(math.Pow(deltaL/sl, 2) + math.Pow(deltaCp/sc, 2) + math.Pow(deltaHp/sh, 2) + Rt*(deltaCp/sc)*(deltaHp/sh))
	return math.Max(0, math.Min(100, result))
}

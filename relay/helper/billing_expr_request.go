package helper

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/maphash"
	"maps"
	"math/bits"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/i18n"
	"github.com/SuperMind/supermind/pkg/billingexpr"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/relaykit/types"
	"github.com/gin-gonic/gin"
)

// ResolveIncomingBillingExprRequestInput freezes the request context a billing
// expression reads. Only expressions that call param() read the body; for the
// others it is not loaded, so a disk-cached body never moves into memory and
// the snapshot does not keep the whole request alive until settlement.
func ResolveIncomingBillingExprRequestInput(c *gin.Context, info *relaycommon.RelayInfo, readsBody bool) (billingexpr.RequestInput, error) {
	if info != nil && info.BillingRequestInput != nil {
		input := cloneRequestInput(*info.BillingRequestInput)
		merged := cloneStringMap(info.RequestHeaders)
		maps.Copy(merged, input.Headers)
		input.Headers = merged
		// A later expression, such as compact repricing, may read a body the
		// first expression did not need.
		if readsBody && input.Body == nil {
			bodyBytes, decoded, err := readIncomingBillingExprBody(c, info, info.Request)
			if err != nil {
				return billingexpr.RequestInput{}, err
			}
			input.Body, input.DecodedBody = bodyBytes, decoded
		}
		return input, nil
	}

	input := billingexpr.RequestInput{}
	var request dto.Request
	if info != nil {
		input.Headers = cloneStringMap(info.RequestHeaders)
		request = info.Request
	}
	if !readsBody {
		return input, nil
	}

	bodyBytes, decoded, err := readIncomingBillingExprBody(c, info, request)
	if err != nil {
		return billingexpr.RequestInput{}, err
	}
	input.Body, input.DecodedBody = bodyBytes, decoded
	return input, nil
}

// ResolveImageBillingRequestInput freezes only the validated scalar image
// parameters needed by pricing. Image files, prompts and base64 payloads are
// deliberately excluded, including for multipart edits.
func ResolveImageBillingRequestInput(c *gin.Context, info *relaycommon.RelayInfo, input billingexpr.RequestInput) (billingexpr.RequestInput, error) {
	request, ok := info.Request.(*dto.ImageRequest)
	if !ok {
		return input, nil
	}
	count, err := request.ImageCount(false)
	if err != nil {
		return input, err
	}
	body := map[string]any{"model": request.Model, "n": count, "size": request.Size, "quality": request.Quality}
	if request.BillingParameters != nil {
		body["parameters"] = request.BillingParameters
	}
	encoded, err := common.Marshal(body)
	if err != nil {
		return input, err
	}
	input.Body = encoded
	// The decoded request holds the prompt and the images, and its n is the
	// client's: param() reads only the validated scalars above.
	input.DecodedBody = nil
	input.ImageCount = &count
	return input, nil
}

func BuildBillingExprRequestInputFromRequest(request dto.Request, headers map[string]string) (billingexpr.RequestInput, error) {
	input := billingexpr.RequestInput{
		Headers: cloneStringMap(headers),
	}
	if request == nil {
		return input, nil
	}

	bodyBytes, err := common.Marshal(request)
	if err != nil {
		return billingexpr.RequestInput{}, err
	}
	input.Body = bodyBytes
	return input, nil
}

// readIncomingBillingExprBody returns the body param() reads and, given the
// decoded request, that request encoded again: param() reads a member from the
// decoded request first, which is what a converted request forwards, and from
// the client body only for members the request type does not model, which a
// pass-through channel forwards as they are. Fields the selected channel does
// not forward are removed from both. The body is read whenever the request
// decoder treats it as JSON, including a multipart Content-Type without a
// boundary.
//
// A body the two readings could disagree on is rejected: one that repeats an
// object member name, since readers differ on which occurrence counts, and one
// with a member name the decoder matched to a field spelled differently. The
// decoder matches field names ignoring letter case, and some request types
// take a snake_case alias of a camelCase field, while param() and a
// pass-through upstream read names exactly. Maps keep the client's names, so a
// tool schema with "ID" and "id" properties is accepted. The checks take one
// pass over the body and one over the decoded request.
func readIncomingBillingExprBody(c *gin.Context, info *relaycommon.RelayInfo, request dto.Request) ([]byte, []byte, error) {
	if c == nil || c.Request == nil {
		return nil, nil, nil
	}
	if !isJSONContentType(c.Request.Header.Get("Content-Type")) && !common.IsJSONRequestBody(c) {
		return nil, nil, nil
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, nil, err
	}
	body, err := storage.Bytes()
	if err != nil {
		return nil, nil, err
	}
	walker := newJSONKeyWalker()
	var decoded []byte
	var index *decodedNameIndex
	if request != nil {
		if decoded, err = common.Marshal(request); err != nil {
			return nil, nil, err
		}
		index = walker.indexNames(decoded)
	}
	var verdict jsonNameVerdict
	if !walker.tooMany {
		verdict = walker.checkNames(body, index)
	}
	if walker.tooMany {
		return nil, nil, types.NewError(errors.New(i18n.T(c, i18n.MsgRelayJSONTooManyMembers, map[string]any{"Max": maxBillingBodyMembers})), types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusRequestEntityTooLarge), types.ErrOptionWithSkipRetry())
	}
	if verdict.duplicate {
		return nil, nil, types.NewError(errors.New(i18n.T(c, i18n.MsgRelayRepeatedJSONKey)), types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
	}
	if verdict.renamed != "" {
		return nil, nil, types.NewError(errors.New(i18n.T(c, i18n.MsgRelayJSONKeyCase, map[string]any{"Field": verdict.renamed})), types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
	}
	return removeChannelDisabledFields(c, info, body, decoded)
}

// removeChannelDisabledFields removes the fields the selected channel does not
// forward, such as service_tier on a channel that does not allow it, from the
// body and the decoded request, as the handlers of these formats do before
// sending a converted request. A pass-through channel forwards them, and
// RemoveDisabledFields then keeps them. Pricing uses the channel selected
// first; a retry on another channel keeps the frozen snapshot.
func removeChannelDisabledFields(c *gin.Context, info *relaycommon.RelayInfo, body, decoded []byte) ([]byte, []byte, error) {
	if info == nil {
		return body, decoded, nil
	}
	switch info.RelayFormat {
	case types.RelayFormatOpenAI, types.RelayFormatClaude, types.RelayFormatOpenAIResponses, types.RelayFormatOpenAIResponsesCompaction:
	default:
		return body, decoded, nil
	}
	setting, other, ok := relaycommon.ChannelBodySettings(c, info.OriginModelName)
	if !ok {
		return body, decoded, nil
	}
	filteredBody, err := relaycommon.RemoveDisabledFields(body, other, setting.PassThroughBodyEnabled)
	if err != nil {
		return nil, nil, err
	}
	if len(decoded) > 0 {
		if decoded, err = relaycommon.RemoveDisabledFields(decoded, other, setting.PassThroughBodyEnabled); err != nil {
			return nil, nil, err
		}
	}
	return filteredBody, decoded, nil
}

// smallKeySet is the member count up to which an object's names are compared
// pairwise; larger objects index them in maps.
const smallKeySet = 16

// maxBillingBodyMembers bounds the object members of a body read for param().
// Each member costs a few hash-map operations, so the bound keeps the check
// near a second of CPU at worst; real requests stay far below it.
const maxBillingBodyMembers = 1 << 20

// maxReportedFieldRunes bounds the field name echoed in a rejection.
const maxReportedFieldRunes = 64

// jsonName is one object member name, as the decoder reads it, with seeded
// hashes of it joined with the path of its object.
type jsonName struct {
	text      []byte // unescaped, invalid UTF-8 replaced as the decoder does
	exact     uint64 // the name itself; also the path of the member's value
	caseFold  uint64 // the name with letter case folded
	aliasFold uint64 // the case fold without underscores; caseFold when there are none
}

// jsonScanFrame is one open object or array. It is kept small: a walk holds
// one per nesting level.
type jsonScanFrame struct {
	path      uint64 // hash of the path from the root to this container
	current   uint64 // object: path of the current member's value; array: index of the current item
	object    bool
	expectKey bool
}

type nameHashes struct {
	exact, fold uint64
}

// jsonObjectNames is the set of member names of one open object, by exact
// and alias-fold hashes: compared pairwise while small, then held in maps, so
// a wide object costs a few words per member.
type jsonObjectNames struct {
	small []nameHashes
	folds map[uint64]uint64   // fold -> exact hash of the first name with that fold
	more  map[uint64]struct{} // further names sharing a fold, by foldedNameKey
}

func (o *jsonObjectNames) add(exact, fold uint64) (duplicate, variant bool) {
	if o.folds == nil {
		for _, seen := range o.small {
			if seen.exact == exact {
				return true, false
			}
			variant = variant || seen.fold == fold
		}
		if len(o.small) < smallKeySet {
			o.small = append(o.small, nameHashes{exact: exact, fold: fold})
			return false, variant
		}
		o.folds = make(map[uint64]uint64, 2*smallKeySet)
		for _, seen := range o.small {
			insertFoldedName(&o.folds, &o.more, seen.exact, seen.fold)
		}
		o.small = o.small[:0]
	}
	return insertFoldedName(&o.folds, &o.more, exact, fold)
}

// decodedNameIndex holds the member names of the decoded request under their
// case fold and, for names with underscores, their alias fold too.
type decodedNameIndex struct {
	folds   map[uint64]uint64   // fold -> exact hash of the first name with that fold
	more    map[uint64]struct{} // further names sharing a fold, by foldedNameKey
	several map[uint64]struct{} // folds shared by more than one name
}

func (d *decodedNameIndex) add(exact, fold uint64) {
	if _, variant := insertFoldedName(&d.folds, &d.more, exact, fold); variant {
		if d.several == nil {
			d.several = make(map[uint64]struct{})
		}
		d.several[fold] = struct{}{}
	}
}

// holds reports whether the decoded request has, at the same place, a name
// with this one's case fold, and whether it has this name exactly.
func (d *decodedNameIndex) holds(name *jsonName) (folded, kept bool) {
	first, folded := d.folds[name.caseFold]
	if !folded || first == name.exact {
		return folded, folded
	}
	_, kept = d.more[foldedNameKey(name.exact, name.caseFold)]
	return true, kept
}

// insertFoldedName adds a name, by its exact and fold hashes, to a set. It
// reports whether the set already had the name under that fold, or else
// whether it had another name with the same fold.
func insertFoldedName(folds *map[uint64]uint64, more *map[uint64]struct{}, exact, fold uint64) (duplicate, variant bool) {
	first, seen := (*folds)[fold]
	switch {
	case !seen:
		(*folds)[fold] = exact
		return false, false
	case first == exact:
		return true, false
	}
	key := foldedNameKey(exact, fold)
	if _, repeated := (*more)[key]; repeated {
		return true, false
	}
	if *more == nil {
		*more = make(map[uint64]struct{})
	}
	(*more)[key] = struct{}{}
	return false, true
}

// foldedNameKey combines a name and one of its folds, so a name held under
// both its case fold and its alias fold has an entry for each.
func foldedNameKey(exact, fold uint64) uint64 {
	return exact ^ bits.RotateLeft64(fold*0x9e3779b97f4a7c15, 31)
}

// jsonKeyWalker reads JSON bodies once each, without building them in memory,
// hashing paths and names with a seed chosen per request so that a client
// cannot craft two that collide. Its buffers and frames are reused across
// walks and across sibling containers, so memory grows with nesting depth and
// object width, not with the body size.
type jsonKeyWalker struct {
	seed    maphash.Seed
	scratch []byte
	fold    []byte
	text    []byte
	index   []byte
	frames  []jsonScanFrame
	objects []jsonObjectNames
	current jsonName // the name being visited, kept here so it is not allocated per name
	tooMany bool     // a walk met more than maxBillingBodyMembers member names
}

func newJSONKeyWalker() *jsonKeyWalker {
	return &jsonKeyWalker{seed: maphash.MakeSeed()}
}

func (w *jsonKeyWalker) hash(parent uint64, kind byte, data []byte) uint64 {
	w.scratch = binary.LittleEndian.AppendUint64(w.scratch[:0], parent)
	w.scratch = append(w.scratch, kind)
	w.scratch = append(w.scratch, data...)
	return maphash.Bytes(w.seed, w.scratch)
}

func (w *jsonKeyWalker) name(path uint64, text []byte) jsonName {
	name := jsonName{text: text, exact: w.hash(path, 'e', text)}
	w.fold = appendFoldedJSONName(w.fold[:0], text)
	name.caseFold = w.hash(path, 'f', w.fold)
	name.aliasFold = name.caseFold
	if bytes.IndexByte(w.fold, '_') >= 0 {
		kept := 0
		for _, b := range w.fold {
			if b != '_' {
				w.fold[kept] = b
				kept++
			}
		}
		name.aliasFold = w.hash(path, 'f', w.fold[:kept])
	}
	return name
}

// walk calls visit for each object member name of body with the name set of
// its object, when names is set. visit returns the path of the member's value
// and false to stop.
func (w *jsonKeyWalker) walk(body []byte, names bool, visit func(name *jsonName, object *jsonObjectNames) (uint64, bool)) {
	w.frames, w.objects = w.frames[:0], w.objects[:0]
	members := 0
	push := func(object bool) {
		path := uint64(0)
		if n := len(w.frames); n > 0 {
			if parent := &w.frames[n-1]; parent.object {
				path = parent.current
			} else {
				w.index = strconv.AppendUint(w.index[:0], parent.current, 10)
				path = w.hash(parent.path, 'i', w.index)
			}
		}
		w.frames = append(w.frames, jsonScanFrame{path: path, object: object, expectKey: object})
		if object && names {
			if len(w.objects) == cap(w.objects) {
				w.objects = append(w.objects, jsonObjectNames{})
			} else {
				w.objects = w.objects[:len(w.objects)+1]
			}
			set := &w.objects[len(w.objects)-1]
			set.small, set.folds, set.more = set.small[:0], nil, nil
		}
	}
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '{':
			push(true)
		case '[':
			push(false)
		case '}', ']':
			if n := len(w.frames); n > 0 {
				if w.frames[n-1].object && names {
					w.objects = w.objects[:len(w.objects)-1]
				}
				w.frames = w.frames[:n-1]
			}
		case ',':
			if n := len(w.frames); n > 0 {
				if frame := &w.frames[n-1]; frame.object {
					frame.expectKey = true
				} else {
					frame.current++
				}
			}
		case '"':
			end, escaped, nonASCII := i+1, false, false
			for end < len(body) && body[end] != '"' {
				switch {
				case body[end] == '\\':
					escaped = true
					end++
				case body[end] >= utf8.RuneSelf:
					nonASCII = true
				}
				end++
			}
			if end >= len(body) {
				// An unterminated string is invalid JSON, which the decoder rejects.
				return
			}
			if n := len(w.frames); n > 0 && w.frames[n-1].object && w.frames[n-1].expectKey {
				if members++; members > maxBillingBodyMembers {
					w.tooMany = true
					return
				}
				frame := &w.frames[n-1]
				frame.expectKey = false
				text := body[i+1 : end]
				if escaped {
					var unescaped string
					if common.Unmarshal(body[i:end+1], &unescaped) == nil {
						text = []byte(unescaped)
					}
				}
				if (escaped || nonASCII) && !utf8.Valid(text) {
					w.text = appendValidJSONName(w.text[:0], text)
					text = w.text
				}
				w.current = w.name(frame.path, text)
				var set *jsonObjectNames
				if names {
					set = &w.objects[len(w.objects)-1]
				}
				path, ok := visit(&w.current, set)
				if !ok {
					return
				}
				frame.current = path
			}
			i = end
		}
	}
}

// indexNames indexes the member names of the decoded request.
func (w *jsonKeyWalker) indexNames(decoded []byte) *decodedNameIndex {
	index := &decodedNameIndex{folds: make(map[uint64]uint64)}
	w.walk(decoded, false, func(name *jsonName, _ *jsonObjectNames) (uint64, bool) {
		index.add(name.exact, name.caseFold)
		if name.aliasFold != name.caseFold {
			index.add(name.exact, name.aliasFold)
		}
		return name.exact, true
	})
	return index
}

// jsonNameVerdict is what checkNames found: a repeated member name, or a
// member name the decoder took for a field spelled differently.
type jsonNameVerdict struct {
	duplicate bool
	renamed   string
}

// checkNames reads the client body. Without a decoded request it looks only
// for repeated names. With one, a name the decoded request does not hold as
// written is rejected when the decoder holds it in other letter case, or, for
// a name with an upper-case or non-ASCII letter, without underscores too: the
// decoder took it for that field, so param() and a pass-through upstream would
// see another request. A lower-case snake_case alias the request type accepts
// passes, and its members are checked at the place of the field it stands for.
// Two names of one object that differ only in case or underscores pass only
// when the decoded request keeps both, as a map does.
func (w *jsonKeyWalker) checkNames(body []byte, index *decodedNameIndex) jsonNameVerdict {
	var verdict jsonNameVerdict
	w.walk(body, true, func(name *jsonName, object *jsonObjectNames) (uint64, bool) {
		duplicate, variant := object.add(name.exact, name.aliasFold)
		if duplicate {
			verdict.duplicate = true
			return 0, false
		}
		if index == nil {
			return name.exact, true
		}
		path := name.exact
		folded, kept := index.holds(name)
		if !kept {
			if folded {
				verdict.renamed = reportedFieldName(name.text)
				return 0, false
			}
			if name.aliasFold != name.caseFold {
				if field, aliased := index.folds[name.aliasFold]; aliased {
					if mayFoldJSONName(name.text) {
						verdict.renamed = reportedFieldName(name.text)
						return 0, false
					}
					if _, several := index.several[name.aliasFold]; !several {
						path = field
					}
				}
			}
		}
		if variant {
			if _, several := index.several[name.aliasFold]; !kept || !several {
				verdict.renamed = reportedFieldName(name.text)
				return 0, false
			}
		}
		return path, true
	})
	return verdict
}

// reportedFieldName is the name echoed in a rejection, cut to a bounded
// length.
func reportedFieldName(text []byte) string {
	if utf8.RuneCount(text) <= maxReportedFieldRunes {
		return string(text)
	}
	cut := 0
	for range maxReportedFieldRunes {
		_, size := utf8.DecodeRune(text[cut:])
		cut += size
	}
	return string(text[:cut]) + "…"
}

// appendValidJSONName appends name with each byte that is not part of valid
// UTF-8 replaced by U+FFFD, as the decoder reads it.
func appendValidJSONName(dst, name []byte) []byte {
	for len(name) > 0 {
		r, size := utf8.DecodeRune(name)
		if r == utf8.RuneError && size == 1 {
			dst = utf8.AppendRune(dst, utf8.RuneError)
		} else {
			dst = append(dst, name[:size]...)
		}
		name = name[size:]
	}
	return dst
}

// mayFoldJSONName reports whether the name has an upper-case ASCII letter or
// a non-ASCII character: a spelling the decoder's case-insensitive match may
// have taken for a field.
func mayFoldJSONName(name []byte) bool {
	for _, b := range name {
		if b >= 'A' && b <= 'Z' || b >= utf8.RuneSelf {
			return true
		}
	}
	return false
}

// appendFoldedJSONName appends a key shared by every name that bytes.EqualFold,
// and the decoder's case-insensitive field matching, treat as equal: each rune
// is replaced by the smallest rune of its simple case-folding orbit. For ASCII
// that is the upper-case letter, which the fast path writes directly.
func appendFoldedJSONName(dst, name []byte) []byte {
	for len(name) > 0 {
		if b := name[0]; b < utf8.RuneSelf {
			if b >= 'a' && b <= 'z' {
				b -= 'a' - 'A'
			}
			dst = append(dst, b)
			name = name[1:]
			continue
		}
		r, size := utf8.DecodeRune(name)
		name = name[size:]
		smallest := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			smallest = min(smallest, f)
		}
		dst = utf8.AppendRune(dst, smallest)
	}
	return dst
}

func cloneRequestInput(src billingexpr.RequestInput) billingexpr.RequestInput {
	input := billingexpr.RequestInput{
		Headers: cloneStringMap(src.Headers),
	}
	if src.ImageCount != nil {
		count := *src.ImageCount
		input.ImageCount = &count
	}
	if len(src.Body) > 0 {
		input.Body = append([]byte(nil), src.Body...)
	}
	if len(src.DecodedBody) > 0 {
		input.DecodedBody = append([]byte(nil), src.DecodedBody...)
	}
	return input
}

func isJSONContentType(contentType string) bool {
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	return strings.HasPrefix(contentType, "application/json")
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return map[string]string{}
	}
	dst := make(map[string]string, len(src))
	for key, value := range src {
		if strings.TrimSpace(key) == "" {
			continue
		}
		dst[key] = value
	}
	return dst
}

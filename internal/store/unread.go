package store

import (
	"cmp"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"sort"
	"sync"
)

type unreadWord struct {
	seq    int64
	author string
}

type chanUnread struct {
	all         uint64
	gen         uint64
	end         int64
	lastUser    string
	hasLastUser bool
	minRead     int64
	words       []unreadWord
}

// unreadCache keeps channel_reads and per-channel unread message tails in memory after one cold
// initialization. When a message is added, edited, or recalled in a single channel, msgCache bumps
// only that channel's gen so only that channel's summary is refreshed from SQLite.
type unreadCache struct {
	mu       sync.Mutex
	loaded   bool
	all      uint64
	readsSeq uint64
	byReader map[string]map[string]int64 // reader -> channel -> readSeq
	byChan   map[string]map[string]int64 // channel -> reader -> readSeq
	chans    map[string]chanUnread
}

func (u *unreadCache) noteRead(channel, reader string, seq int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.readsSeq++
	if !u.loaded {
		return
	}
	rm := u.byReader[reader]
	if rm == nil {
		rm = map[string]int64{}
		u.byReader[reader] = rm
	}
	prev, existed := rm[channel]
	if existed && seq <= prev {
		return
	}
	rm[channel] = seq
	cm := u.byChan[channel]
	if cm == nil {
		cm = map[string]int64{}
		u.byChan[channel] = cm
	}
	cm[reader] = seq

	cu, has := u.chans[channel]
	if !has {
		return
	}
	if !existed && seq < cu.minRead {
		delete(u.chans, channel)
		return
	}
	if newMin, ok := minSeqOf(cm); ok && newMin > cu.minRead {
		cu.words = trimUnreadWords(cu.words, newMin)
		cu.minRead = newMin
		u.chans[channel] = cu
	}
}

func minSeqOf(cm map[string]int64) (int64, bool) {
	first := true
	var m int64
	for _, s := range cm {
		if first || s < m {
			m = s
			first = false
		}
	}
	return m, !first
}

func trimUnreadWords(words []unreadWord, minRead int64) []unreadWord {
	if len(words) == 0 || words[0].seq > minRead {
		return words
	}
	i := sort.Search(len(words), func(i int) bool { return words[i].seq > minRead })
	if i >= len(words) {
		return nil
	}
	return slices.Clone(words[i:])
}

func (s *Store) ensureUnreadLoaded() error {
	for range 3 {
		msgAll, gens := s.msgs.snapshotVersions()
		s.unread.mu.Lock()
		if s.unread.loaded && s.unread.all == msgAll {
			s.unread.mu.Unlock()
			return nil
		}
		rseq := s.unread.readsSeq
		s.unread.mu.Unlock()

		byReader := map[string]map[string]int64{}
		byChan := map[string]map[string]int64{}
		rrows, err := s.db.Query(`SELECT channel, reader, seq FROM channel_reads`)
		if err != nil {
			return err
		}
		for rrows.Next() {
			var ch, rd string
			var seq int64
			if err := rrows.Scan(&ch, &rd, &seq); err != nil {
				rrows.Close()
				return err
			}
			if byReader[rd] == nil {
				byReader[rd] = map[string]int64{}
			}
			byReader[rd][ch] = seq
			if byChan[ch] == nil {
				byChan[ch] = map[string]int64{}
			}
			byChan[ch][rd] = seq
		}
		rrows.Close()
		if err := rrows.Err(); err != nil {
			return err
		}

		chans := make(map[string]chanUnread, len(byChan))
		for ch, cm := range byChan {
			minR, _ := minSeqOf(cm)
			chans[ch] = chanUnread{all: msgAll, gen: gens[ch], minRead: minR}
		}

		if len(byChan) > 0 {
			erows, err := s.db.Query(`SELECT r.channel,
				COALESCE((SELECT MAX(m.seq) FROM channel_messages m WHERE m.channel = r.channel), 0),
				(SELECT m.author FROM channel_messages m WHERE m.channel = r.channel AND m.gone = 0 AND m.kind = 'user' ORDER BY m.seq DESC LIMIT 1)
				FROM (SELECT DISTINCT channel FROM channel_reads) r`)
			if err != nil {
				return err
			}
			for erows.Next() {
				var ch string
				var end int64
				var lastUser sql.NullString
				if err := erows.Scan(&ch, &end, &lastUser); err != nil {
					erows.Close()
					return err
				}
				cu, ok := chans[ch]
				if !ok {
					continue
				}
				cu.end = end
				cu.lastUser = lastUser.String
				cu.hasLastUser = lastUser.Valid
				chans[ch] = cu
			}
			erows.Close()
			if err := erows.Err(); err != nil {
				return err
			}

			wrows, err := s.db.Query(`SELECT m.channel, m.seq, m.author
				FROM (SELECT channel, MIN(seq) AS min_seq FROM channel_reads GROUP BY channel) r
				JOIN channel_messages m ON m.channel = r.channel AND m.seq > r.min_seq
				WHERE m.gone = 0 AND m.kind IN ('user', 'said')
				ORDER BY m.channel, m.seq`)
			if err != nil {
				return err
			}
			for wrows.Next() {
				var ch, author string
				var seq int64
				if err := wrows.Scan(&ch, &seq, &author); err != nil {
					wrows.Close()
					return err
				}
				cu, ok := chans[ch]
				if !ok || seq <= cu.minRead {
					continue
				}
				cu.words = append(cu.words, unreadWord{seq: seq, author: author})
				chans[ch] = cu
			}
			wrows.Close()
			if err := wrows.Err(); err != nil {
				return err
			}
		}

		nowAll, nowGens := s.msgs.snapshotVersions()
		s.unread.mu.Lock()
		if s.unread.readsSeq != rseq || nowAll != msgAll {
			s.unread.mu.Unlock()
			continue
		}
		for ch := range chans {
			if nowGens[ch] != gens[ch] {
				delete(chans, ch)
			}
		}
		s.unread.loaded = true
		s.unread.all = msgAll
		s.unread.byReader = byReader
		s.unread.byChan = byChan
		s.unread.chans = chans
		s.unread.mu.Unlock()
		return nil
	}
	return nil
}

func (s *Store) loadChanUnread(ch string, minRead int64) (chanUnread, error) {
	msgAll, msgGen := s.msgs.version(ch)
	var end int64
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM channel_messages WHERE channel = ?`, ch).Scan(&end); err != nil {
		return chanUnread{}, err
	}
	cu := chanUnread{all: msgAll, gen: msgGen, end: end, minRead: minRead}
	if end > 0 {
		var lastUser string
		err := s.db.QueryRow(`SELECT author FROM channel_messages WHERE channel = ? AND gone = 0 AND kind = 'user' ORDER BY seq DESC LIMIT 1`, ch).Scan(&lastUser)
		if err == nil {
			cu.lastUser = lastUser
			cu.hasLastUser = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			return chanUnread{}, err
		}
		if minRead < end {
			rows, err := s.db.Query(`SELECT seq, author FROM channel_messages WHERE channel = ? AND seq > ? AND gone = 0 AND kind IN ('user', 'said') ORDER BY seq`, ch, minRead)
			if err != nil {
				return chanUnread{}, err
			}
			for rows.Next() {
				var w unreadWord
				if err := rows.Scan(&w.seq, &w.author); err != nil {
					rows.Close()
					return chanUnread{}, err
				}
				cu.words = append(cu.words, w)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return chanUnread{}, err
			}
		}
	}

	curAll, curGen := s.msgs.version(ch)
	s.unread.mu.Lock()
	if s.unread.loaded && s.unread.all == curAll && curAll == msgAll && curGen == msgGen {
		if curMin, ok := minSeqOf(s.unread.byChan[ch]); ok && curMin >= minRead {
			cached := cu
			if curMin > minRead {
				cached.words = trimUnreadWords(cached.words, curMin)
				cached.minRead = curMin
			}
			if s.unread.chans == nil {
				s.unread.chans = map[string]chanUnread{}
			}
			s.unread.chans[ch] = cached
		}
	}
	s.unread.mu.Unlock()
	return cu, nil
}

func evalUnread(ch string, readSeq int64, cu chanUnread, not []string) Unread {
	mine := cu.hasLastUser && slices.Contains(not, cu.lastUser)
	var n int64
	if readSeq < cu.end && len(cu.words) > 0 {
		i := sort.Search(len(cu.words), func(i int) bool { return cu.words[i].seq > readSeq })
		for _, w := range cu.words[i:] {
			if !slices.Contains(not, w.author) {
				n++
			}
		}
	}
	return Unread{Channel: ch, Read: readSeq, End: cu.end, N: n, Mine: mine}
}

// UnreadChannel computes unread statistics for a single channel that reader has read part of.
// ok is false when reader has no read entry in channel_reads for channel.
func (s *Store) UnreadChannel(channel, reader string, mine ...string) (Unread, bool, error) {
	if err := s.ensureUnreadLoaded(); err != nil {
		return Unread{}, false, err
	}
	msgAll, msgGen := s.msgs.version(channel)
	s.unread.mu.Lock()
	if !s.unread.loaded || s.unread.all != msgAll {
		s.unread.mu.Unlock()
		return s.unreadChannelDirect(channel, reader, mine...)
	}
	readSeq, hasRead := s.unread.byReader[reader][channel]
	if !hasRead {
		s.unread.mu.Unlock()
		return Unread{}, false, nil
	}
	cu, hasChan := s.unread.chans[channel]
	minRead, _ := minSeqOf(s.unread.byChan[channel])
	s.unread.mu.Unlock()

	if !hasChan || cu.all != msgAll || cu.gen != msgGen || readSeq < cu.minRead {
		if readSeq < minRead {
			minRead = readSeq
		}
		var err error
		cu, err = s.loadChanUnread(channel, minRead)
		if err != nil {
			return Unread{}, false, err
		}
	}
	not := make([]string, 0, 1+len(mine))
	not = append(not, reader)
	not = append(not, mine...)
	return evalUnread(channel, readSeq, cu, not), true, nil
}

func (s *Store) unreadChannelDirect(channel, reader string, mine ...string) (Unread, bool, error) {
	readSeq, err := s.ChannelReadOf(channel, reader)
	if err != nil || readSeq == 0 {
		return Unread{}, false, err
	}
	cu, err := s.loadChanUnread(channel, readSeq)
	if err != nil {
		return Unread{}, false, err
	}
	not := append([]string{reader}, mine...)
	return evalUnread(channel, readSeq, cu, not), true, nil
}

// UnreadChannels returns reader's unread statistics for all channels reader has read part of,
// refreshing at most the channels whose messages changed since last read.
func (s *Store) unreadOfCached(reader string, mine ...string) ([]Unread, error) {
	if err := s.ensureUnreadLoaded(); err != nil {
		return nil, err
	}
	msgAll, gens := s.msgs.snapshotVersions()
	s.unread.mu.Lock()
	if !s.unread.loaded || s.unread.all != msgAll {
		s.unread.mu.Unlock()
		return s.unreadOfSQL(reader, mine...)
	}
	reads := maps.Clone(s.unread.byReader[reader])
	if len(reads) == 0 {
		s.unread.mu.Unlock()
		return nil, nil
	}
	type miss struct {
		ch      string
		readSeq int64
		minRead int64
	}
	not := make([]string, 0, 1+len(mine))
	not = append(not, reader)
	not = append(not, mine...)
	out := make([]Unread, 0, len(reads))
	var misses []miss
	for ch, readSeq := range reads {
		cu, ok := s.unread.chans[ch]
		if ok && cu.all == msgAll && cu.gen == gens[ch] && readSeq >= cu.minRead {
			out = append(out, evalUnread(ch, readSeq, cu, not))
			continue
		}
		minR, hasMin := minSeqOf(s.unread.byChan[ch])
		if !hasMin || readSeq < minR {
			minR = readSeq
		}
		misses = append(misses, miss{ch: ch, readSeq: readSeq, minRead: minR})
	}
	s.unread.mu.Unlock()

	for _, m := range misses {
		cu, err := s.loadChanUnread(m.ch, m.minRead)
		if err != nil {
			return nil, err
		}
		out = append(out, evalUnread(m.ch, m.readSeq, cu, not))
	}
	slices.SortFunc(out, func(a, b Unread) int { return cmp.Compare(a.Channel, b.Channel) })
	return out, nil
}

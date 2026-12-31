package main

import (
	"github.com/egoist/mygo"
	"soryvu/internal/lan"
)

func (m *mobile) clearSearch() {
	m.searchID++
	m.searching.Set(false)
	m.results.Set(new([]lan.Candidate))
}
func (m *mobile) search() {
	if m.searching.Peek() || m.host != nil || m.receiver != nil {
		return
	}
	m.clearSearch()
	id := m.searchID
	m.searching.Set(true)
	m.status.Set("Mencari host di jaringan ini...")
	go func() {
		hosts, e := lan.Nearby()
		mygo.RunOnMain(func() { m.finishSearch(id, hosts, e) })
	}()
}
func (m *mobile) finishSearch(id int, hosts []lan.Candidate, e error) {
	if id != m.searchID || m.host != nil || m.receiver != nil {
		return
	}
	m.searching.Set(false)
	if e != nil {
		m.status.Set("Discovery gagal. Gunakan alamat manual.")
		return
	}
	if len(hosts) == 0 {
		m.status.Set("Belum ditemukan. Tekan Tampilkan 60 dtk di host lalu cari lagi di jaringan yang sama.")
		return
	}
	m.results.Set(&hosts)
	m.status.Set("Pilih host yang sidik jarinya cocok.")
}

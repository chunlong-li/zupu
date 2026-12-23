package handler

import (
	"net/http"
	"testing"
)

// 导入新建：卒年列填「失考/已故」等去世标记，应写入 death_era 并清空日期列，
// 不能因为只在新库新建而丢掉标记（否则会被当成在世）。
func TestImportDeathMarkIntoNewDB(t *testing.T) {
	src, _ := newIOTestEnv(t)
	seedJiantiao(t, src.DB)
	rows := exportCSV(t, src)
	clearColumns(t, rows, "ID", "生父ID", "生母ID")
	setCell(t, rows, "李归生", "去世日期(公历)", "失考")
	setCell(t, rows, "李归嗣", "去世日期(公历)", "已故")

	dst, dstDB := newIOTestEnv(t)
	w := importCSV(t, dst, encodeCSV(rows), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("导入失败: %d %s", w.Code, w.Body.String())
	}
	for _, tc := range []struct{ name, want string }{
		{"李归生", "失考"},
		{"李归嗣", "已故"},
	} {
		var greg, lunar, ganzhi, era string
		err := dstDB.QueryRow(`SELECT COALESCE(death_gregorian,''), COALESCE(death_lunar,''), COALESCE(death_ganzhi,''), COALESCE(death_era,'')
			FROM members WHERE name=?`, tc.name).Scan(&greg, &lunar, &ganzhi, &era)
		if err != nil {
			t.Fatalf("查询 %s 失败: %v", tc.name, err)
		}
		if era != tc.want || greg != "" || lunar != "" || ganzhi != "" {
			t.Errorf("%s 导入后 era=%q greg=%q lunar=%q ganzhi=%q, want era=%q 且日期空", tc.name, era, greg, lunar, ganzhi, tc.want)
		}
	}
}

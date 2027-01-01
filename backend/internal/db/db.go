package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"familytree/internal/config"
	"familytree/internal/lunar"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

// Path 返回 SQLite 数据库文件路径（数据根目录下的 data/familytree.db）。
// fpk 的 cmd/main 判断「是否首次安装（还没有数据库）」时也按这个路径检查，两处必须一致。
func Path(cfg *config.Config) string {
	return filepath.Join(cfg.DataDir, "data", "familytree.db")
}

// Init 初始化数据库连接并自动建表
func Init(cfg *config.Config) (*sql.DB, error) {
	// 确保目录存在
	dataDir := filepath.Join(cfg.DataDir, "data")
	uploadDir := filepath.Join(cfg.DataDir, "upload")
	backupDir := filepath.Join(cfg.DataDir, "backup")
	for _, d := range []string{dataDir, uploadDir, backupDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, fmt.Errorf("创建目录 %s 失败: %w", d, err)
		}
	}

	dbPath := Path(cfg)
	database, err := sql.Open("sqlite3", dbPath+"?_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}

	if err := migrate(database); err != nil {
		return nil, err
	}

	if err := seedAdmin(database, cfg); err != nil {
		return nil, err
	}

	return database, nil
}

// hashPassword 密码哈希（bcrypt，cost=12；与 handler 包登录逻辑一致）
func hashPassword(pw string) string {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	if err != nil {
		return ""
	}
	return string(b)
}

// seedAdmin 首次启动创建管理员账号
func seedAdmin(database *sql.DB, cfg *config.Config) error {
	var count int
	err := database.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	// 密码需哈希后入库（登录时与 hashPassword(输入) 比对）
	_, err = database.Exec(`INSERT INTO users (username, password, role) VALUES (?,?,?)`,
		cfg.AdminUser, hashPassword(cfg.AdminPass), "超级管理员")
	return err
}

// migrate 自动建表
func migrate(database *sql.DB) error {
	schema := `
CREATE TABLE IF NOT EXISTS members (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    generation INT NOT NULL DEFAULT 1,
    branch VARCHAR(64) DEFAULT '',
    branch_id INT DEFAULT 0,
    surname VARCHAR(16) DEFAULT '',
    given_name VARCHAR(64) DEFAULT '',
    name VARCHAR(64) NOT NULL,
    zi VARCHAR(64) DEFAULT '',
    hao VARCHAR(64) DEFAULT '',
    generation_word VARCHAR(16) DEFAULT '',
    rank VARCHAR(16) DEFAULT '',
    gender TINYINT NOT NULL DEFAULT 1,
    father_id INT DEFAULT 0,
    mother_id INT DEFAULT 0,
    mother_spouse_id INT DEFAULT 0,
    clan_type VARCHAR(16) DEFAULT '本生',
    record_type VARCHAR(8) DEFAULT '内纪',
    foster_father_id INT DEFAULT 0,
    birth_gregorian VARCHAR(16) DEFAULT '',
    birth_lunar VARCHAR(32) DEFAULT '',
    birth_ganzhi VARCHAR(16) DEFAULT '',
    birth_era VARCHAR(32) DEFAULT '',
    death_gregorian VARCHAR(16) DEFAULT '',
    death_lunar VARCHAR(32) DEFAULT '',
    death_ganzhi VARCHAR(16) DEFAULT '',
    death_era VARCHAR(32) DEFAULT '',
    lifespan INT DEFAULT 0,
    native_place VARCHAR(128) DEFAULT '',
    current_place VARCHAR(128) DEFAULT '',
    title VARCHAR(128) DEFAULT '',
    occupation VARCHAR(64) DEFAULT '',
    education VARCHAR(64) DEFAULT '',
    biography TEXT DEFAULT '',
    burial_place VARCHAR(128) DEFAULT '',
    burial_lng REAL DEFAULT 0,
    burial_lat REAL DEFAULT 0,
    portrait VARCHAR(256) DEFAULT '',
    married_out VARCHAR(256) DEFAULT '',
    former_name VARCHAR(256) DEFAULT '',
    phone VARCHAR(20) DEFAULT '',
    dna_haploid VARCHAR(128) DEFAULT '',
    dna_diploid VARCHAR(128) DEFAULT '',
    dna_mito VARCHAR(128) DEFAULT '',
    no_heir TINYINT DEFAULT 0,
    lost_contact TINYINT DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS spouses (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    member_id INT NOT NULL,
    -- 本人若同时是族内成员（上门女婿/族内女儿等），指向其 members 记录；0=谱外配偶/未认定
    linked_member_id INT DEFAULT 0,
    surname VARCHAR(16) DEFAULT '',
    given_name VARCHAR(64) DEFAULT '',
    name VARCHAR(64) NOT NULL,
    type VARCHAR(16) DEFAULT '正配',
    -- 婚姻状态（''=未填/按卒年自动推断；在婚/丧偶/离婚/改嫁/未详；在婚单独存值用于覆盖自动推断）
    marital_status VARCHAR(16) DEFAULT '',
    -- 婚次（第 N 任，1 起；老库由 migrateSpouseOrder 按既有显示顺序回填）
    sort_order INT DEFAULT 0,
    -- 女儿配偶的「入赘 / 女婿」标记（''=未标/老数据不显示；入赘=招婿；女婿=非入赘）。
    -- 只对「本人是女性成员（女儿）」的配偶有意义；男性（儿子）的配偶恒为 ''。
    son_in_law_type VARCHAR(16) DEFAULT '',
    family VARCHAR(128) DEFAULT '',
    birth_gregorian VARCHAR(16) DEFAULT '',
    birth_lunar VARCHAR(32) DEFAULT '',
    birth_ganzhi VARCHAR(16) DEFAULT '',
    birth_era VARCHAR(32) DEFAULT '',
    death_gregorian VARCHAR(16) DEFAULT '',
    death_lunar VARCHAR(32) DEFAULT '',
    death_ganzhi VARCHAR(16) DEFAULT '',
    death_era VARCHAR(32) DEFAULT '',
    occupation VARCHAR(64) DEFAULT '',
    education VARCHAR(64) DEFAULT '',
    biography TEXT DEFAULT '',
    remark VARCHAR(256) DEFAULT '',
    phone VARCHAR(20) DEFAULT '',
    dna_haploid VARCHAR(128) DEFAULT '',
    dna_diploid VARCHAR(128) DEFAULT '',
    dna_mito VARCHAR(128) DEFAULT ''
);

CREATE TABLE IF NOT EXISTS generation_words (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    branch VARCHAR(64) DEFAULT '',
    poem TEXT DEFAULT '',
    words_array TEXT DEFAULT '[]',
    start_generation INT DEFAULT 1
);

CREATE TABLE IF NOT EXISTS branches (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name VARCHAR(64) NOT NULL UNIQUE,
    sort_order INT DEFAULT 0,
    remark VARCHAR(256) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    year VARCHAR(16) DEFAULT '',
    title VARCHAR(128) NOT NULL,
    content TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS articles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    category VARCHAR(32) DEFAULT '谱序',
    title VARCHAR(128) NOT NULL,
    author VARCHAR(64) DEFAULT '',
    year VARCHAR(16) DEFAULT '',
    content TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 祠墓总表：祠堂与祖茔共用（旧版只有 name/location/description/photo 四个字段，
-- 仍是「谱头文化 → 祠墓」tab 的数据源，四字段语义不改）。
-- 祠宇志 / 茔墓志 在此表上扩展：kind 区分两类条目，各自的专属字段直接同表（宽表，与 members 同风格），
-- 只有真正 1:N 的多条内容（始建重修 / 楹联匾额 / 族产公田）才拆子表，避免建平行主表。
CREATE TABLE IF NOT EXISTS cemeteries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name VARCHAR(128) NOT NULL,
    location VARCHAR(256) DEFAULT '',
    description TEXT DEFAULT '',
    photo VARCHAR(256) DEFAULT '',
    kind VARCHAR(8) DEFAULT '',
    shrine_type VARCHAR(16) DEFAULT '祠堂',
    lng REAL DEFAULT 0,
    lat REAL DEFAULT 0,
    architecture TEXT DEFAULT '',
    spirit_layout TEXT DEFAULT '',
    ritual TEXT DEFAULT '',
    photos TEXT DEFAULT '',
    plan_images TEXT DEFAULT '',
    sort_order INT DEFAULT 0,
    member_id INT DEFAULT NULL,
    owner_name VARCHAR(64) DEFAULT '',
    generation INT DEFAULT 0,
    birth VARCHAR(32) DEFAULT '',
    death VARCHAR(32) DEFAULT '',
    epitaph TEXT DEFAULT '',
    mountain_orientation VARCHAR(64) DEFAULT '',
    updated_at VARCHAR(32) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (member_id) REFERENCES members(id) ON DELETE SET NULL
);
-- ⚠️ 注意：cemeteries 的 kind 索引不能写在这里 —— 老库的 cemeteries 表还没有 kind 列，
-- 而本次 schema 是先执行、再跑 ALTER 补列；索引必须等 ALTER 之后建（见 migrate 末尾）。

-- 祠宇志子表①：始建与重修历史（年份 + 事件 + 说明），一座祠宇可多条
CREATE TABLE IF NOT EXISTS shrine_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    cemetery_id INT NOT NULL,
    year VARCHAR(32) DEFAULT '',
    event VARCHAR(64) DEFAULT '',
    note TEXT DEFAULT '',
    sort_order INT DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_shrine_history_cemetery ON shrine_history (cemetery_id, sort_order, id);

-- 祠宇志子表②：楹联匾额（类型 + 位置 + 内容），可多条
-- kind：匾额 / 对联 / 其他（"其他"＝找不到对应分类时的兜底）；空 = 未分类（旧数据不猜）
-- position 仍是自由文本（大门额 / 大门联 / 神龛联 / 厅柱联 / 正厅横匾 …）
CREATE TABLE IF NOT EXISTS shrine_couplets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    cemetery_id INT NOT NULL,
    kind VARCHAR(16) DEFAULT '',
    position VARCHAR(32) DEFAULT '',
    content TEXT DEFAULT '',
    sort_order INT DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_shrine_couplets_cemetery ON shrine_couplets (cemetery_id, sort_order, id);

-- 祠宇志子表③：族产公田（名称 + 面积 + 说明），可多条
CREATE TABLE IF NOT EXISTS shrine_properties (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    cemetery_id INT NOT NULL,
    name VARCHAR(128) DEFAULT '',
    area VARCHAR(64) DEFAULT '',
    note TEXT DEFAULT '',
    sort_order INT DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_shrine_properties_cemetery ON shrine_properties (cemetery_id, sort_order, id);

CREATE TABLE IF NOT EXISTS biographies (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    person_type VARCHAR(16) DEFAULT 'member',
    member_id INT DEFAULT 0,
    spouse_id INT DEFAULT 0,
    name VARCHAR(64) DEFAULT '',
    zi VARCHAR(32) DEFAULT '',
    hao VARCHAR(32) DEFAULT '',
    gender VARCHAR(8) DEFAULT '',
    birth_gregorian VARCHAR(32) DEFAULT '',
    birth_lunar VARCHAR(64) DEFAULT '',
    birth_era VARCHAR(64) DEFAULT '',
    death_gregorian VARCHAR(32) DEFAULT '',
    death_lunar VARCHAR(64) DEFAULT '',
    death_era VARCHAR(64) DEFAULT '',
    native_place VARCHAR(128) DEFAULT '',
    current_place VARCHAR(128) DEFAULT '',
    title VARCHAR(64) DEFAULT '',
    occupation VARCHAR(64) DEFAULT '',
    honors VARCHAR(256) DEFAULT '',
    portrait VARCHAR(512) DEFAULT '',
    summary TEXT DEFAULT '',
    content TEXT DEFAULT '',
    reason VARCHAR(256) DEFAULT '',
    sort_year INT DEFAULT 0,
    sort_order INT DEFAULT 0,
    public INT DEFAULT 1,
    created_by VARCHAR(64) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_bio_member ON biographies (member_id);

CREATE INDEX IF NOT EXISTS idx_bio_spouse ON biographies (spouse_id);

CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username VARCHAR(64) NOT NULL UNIQUE,
    password VARCHAR(128) NOT NULL,
    role VARCHAR(32) DEFAULT '族员',
    branch VARCHAR(64) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 多设备 token：手机 App 用长时 token（不覆盖 users.token，网页登录不会把它顶掉）
CREATE TABLE IF NOT EXISTS user_tokens (
    token VARCHAR(128) PRIMARY KEY,
    user_id INT NOT NULL,
    client VARCHAR(32) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    expires_at DATETIME,
    last_used_at DATETIME
);

CREATE INDEX IF NOT EXISTS idx_user_tokens_user ON user_tokens (user_id);

CREATE TABLE IF NOT EXISTS operation_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INT DEFAULT 0,
    action VARCHAR(64) DEFAULT '',
    target VARCHAR(64) DEFAULT '',
    detail TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS attachments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    member_id INT DEFAULT 0,
    category VARCHAR(32) DEFAULT '照片',
    path VARCHAR(256) DEFAULT '',
    description VARCHAR(256) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS media_assets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    path VARCHAR(256) DEFAULT '',
    type VARCHAR(16) DEFAULT 'image',
    category VARCHAR(32) DEFAULT '其他',
    title VARCHAR(128) DEFAULT '',
    description VARCHAR(512) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS settings (
    key VARCHAR(64) PRIMARY KEY,
    value TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS member_bio_entries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    member_id INT NOT NULL,
    title VARCHAR(64) DEFAULT '',
    content TEXT DEFAULT '',
    sort_order INT DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS spouse_bio_entries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    spouse_id INT NOT NULL,
    title VARCHAR(64) DEFAULT '',
    content TEXT DEFAULT '',
    sort_order INT DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 资料来源：一个成员可有多条（族谱旧谱／口述／墓碑／家书／方志／其他，kind 可自定义），
-- 用于谱书行传页的「据：…」小字脚注。用独立子表而不是 members 上加一列 source_note：
-- 单列存不下多条、也分不出类型；整库备份（zip 内的 familytree.db）天然带上此表。
CREATE TABLE IF NOT EXISTS member_sources (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    member_id INT NOT NULL,
    "text" VARCHAR(500) DEFAULT '',
    kind VARCHAR(32) DEFAULT '其他',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_member_sources_member ON member_sources (member_id, id);

CREATE TABLE IF NOT EXISTS entity_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    entity_type VARCHAR(16) NOT NULL DEFAULT 'member',
    entity_id INT NOT NULL,
    version_no INT NOT NULL DEFAULT 1,
    snapshot TEXT DEFAULT '',
    changed_by INT DEFAULT 0,
    changed_by_name VARCHAR(64) DEFAULT '',
    note VARCHAR(256) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_entity_versions ON entity_versions (entity_type, entity_id, version_no);

CREATE TABLE IF NOT EXISTS edit_drafts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    entity_type VARCHAR(16) NOT NULL DEFAULT 'member',
    action VARCHAR(16) NOT NULL DEFAULT 'create',
    entity_id INT DEFAULT 0,
    payload TEXT DEFAULT '',
    changes TEXT DEFAULT '',
    submitted_by INT DEFAULT 0,
    submitted_by_name VARCHAR(64) DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    reviewer_by INT DEFAULT 0,
    reviewer_name VARCHAR(64) DEFAULT '',
    reason VARCHAR(512) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    reviewed_at DATETIME
);
CREATE INDEX IF NOT EXISTS idx_edit_drafts_status ON edit_drafts (status, id);

-- 微信数据采集（族人自助填报）：采集链接 token + 提交记录（提交内容本身进 edit_drafts 审核队列）
CREATE TABLE IF NOT EXISTS collect_tokens (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    token VARCHAR(64) NOT NULL UNIQUE,
    note VARCHAR(200) DEFAULT '',
    expires_at VARCHAR(40) DEFAULT '',
    allow_append INTEGER DEFAULT 0,
    disabled INTEGER DEFAULT 0,
    created_by INT DEFAULT 0,
    created_by_name VARCHAR(64) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_collect_tokens_token ON collect_tokens (token, disabled);

CREATE TABLE IF NOT EXISTS collect_submissions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    token VARCHAR(64) NOT NULL,
    draft_id INT DEFAULT 0,
    member_name VARCHAR(128) DEFAULT '',
    father_key VARCHAR(128) DEFAULT '',
    branch_id INT DEFAULT 0,
    branch VARCHAR(128) DEFAULT '',
    branch_key VARCHAR(128) DEFAULT '',
    target_member_id INT DEFAULT 0,
    result_member_id INT DEFAULT 0,
    ip VARCHAR(64) DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    reviewed_at DATETIME
);
CREATE INDEX IF NOT EXISTS idx_collect_submissions_token ON collect_submissions (token, status);
CREATE INDEX IF NOT EXISTS idx_collect_submissions_draft ON collect_submissions (draft_id);

-- 微信采集的「亲属自述」明细（payload 里也完整保存一份；此表为可查索引，提交时写入）
CREATE TABLE IF NOT EXISTS collect_relatives (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    draft_id INT DEFAULT 0,
    submission_id INT DEFAULT 0,
    owner_name VARCHAR(128) DEFAULT '',
    owner_generation INT DEFAULT 0,
    owner_father VARCHAR(128) DEFAULT '',
    owner_branch VARCHAR(128) DEFAULT '',
    relation VARCHAR(32) DEFAULT '',
    target_name VARCHAR(128) DEFAULT '',
    target_father VARCHAR(128) DEFAULT '',
    branch_id INT DEFAULT 0,
    branch VARCHAR(128) DEFAULT '',
    note VARCHAR(200) DEFAULT '',
    rank VARCHAR(32) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_collect_relatives_draft ON collect_relatives (draft_id);
CREATE INDEX IF NOT EXISTS idx_collect_relatives_target ON collect_relatives (target_name);

-- 采集交叉比对结果（只产出待确认建议/冲突，不自动写库）
CREATE TABLE IF NOT EXISTS collect_suggestions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind VARCHAR(16) NOT NULL DEFAULT 'relation',
    relation VARCHAR(64) DEFAULT '',
    confidence VARCHAR(8) DEFAULT 'medium',
    title VARCHAR(255) DEFAULT '',
    reason TEXT DEFAULT '',
    pair_key VARCHAR(255) NOT NULL UNIQUE,
    subject_a TEXT DEFAULT '',
    subject_b TEXT DEFAULT '',
    evidence TEXT DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    reviewer_by INT DEFAULT 0,
    reviewer_name VARCHAR(64) DEFAULT '',
    review_reason VARCHAR(512) DEFAULT '',
    applied TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    reviewed_at DATETIME
);
CREATE INDEX IF NOT EXISTS idx_collect_suggestions_status ON collect_suggestions (status, id);

-- 采集交叉比对「确认」后写入的成员关系（成员详情「亲属关系」会展示；未入谱前先按草稿挂起，入谱后自动补齐成员 id）
CREATE TABLE IF NOT EXISTS member_relations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    member_a_id INT DEFAULT 0,
    member_b_id INT DEFAULT 0,
    draft_a_id INT DEFAULT 0,
    draft_b_id INT DEFAULT 0,
    name_a VARCHAR(128) DEFAULT '',
    name_b VARCHAR(128) DEFAULT '',
    relation VARCHAR(64) DEFAULT '',
    confidence VARCHAR(8) DEFAULT '',
    source VARCHAR(32) DEFAULT 'collect_cross',
    evidence TEXT DEFAULT '',
    suggestion_id INT DEFAULT 0,
    confirmed_by INT DEFAULT 0,
    confirmed_by_name VARCHAR(64) DEFAULT '',
    confirmed_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_member_relations_a ON member_relations (member_a_id);
CREATE INDEX IF NOT EXISTS idx_member_relations_b ON member_relations (member_b_id);
CREATE INDEX IF NOT EXISTS idx_member_relations_draft_a ON member_relations (draft_a_id);
CREATE INDEX IF NOT EXISTS idx_member_relations_draft_b ON member_relations (draft_b_id);

CREATE TABLE IF NOT EXISTS incense_offers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INT DEFAULT 0,
    username VARCHAR(64) DEFAULT '',
    count INT DEFAULT 3,
    offered_at INTEGER DEFAULT 0,
    expires_at INTEGER DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_incense_offers_expires ON incense_offers (expires_at);

CREATE TABLE IF NOT EXISTS traditions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title VARCHAR(128) NOT NULL,
    lunar_month INT DEFAULT 1,
    lunar_day INT DEFAULT 1,
    is_leap_month INT DEFAULT 0,
    description TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS migrations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    from_place VARCHAR(128) DEFAULT '',
    to_place VARCHAR(128) DEFAULT '',
    era VARCHAR(64) DEFAULT '',
    year INT DEFAULT 0,
    branch VARCHAR(64) DEFAULT '',
    member_ids TEXT DEFAULT '',
    member_count INT DEFAULT 0,
    description TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS account_books (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title VARCHAR(128) NOT NULL DEFAULT '',
    year INT DEFAULT 0,
    project VARCHAR(128) DEFAULT '',
    sort_order INT DEFAULT 0,
    is_pinned INT DEFAULT 0,
    book_type VARCHAR(16) DEFAULT 'project',
    description TEXT DEFAULT '',
    status VARCHAR(16) DEFAULT 'open',
    is_public INT DEFAULT 1,
    initial_balance REAL DEFAULT 0,
    merit_title VARCHAR(160) DEFAULT '',
    merit_threshold REAL DEFAULT 0,
    merit_numeral VARCHAR(16) DEFAULT 'arabic',
    merit_show_amount INT DEFAULT 1,
    merit_footer VARCHAR(255) DEFAULT '',
    created_by INT DEFAULT 0,
    created_by_name VARCHAR(64) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS account_entries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    book_id INT NOT NULL,
    kind VARCHAR(8) NOT NULL DEFAULT 'in',
    amount REAL DEFAULT 0,
    category VARCHAR(64) DEFAULT '',
    entry_date VARCHAR(32) DEFAULT '',
    summary VARCHAR(512) DEFAULT '',
    handler VARCHAR(64) DEFAULT '',
    voucher VARCHAR(1024) DEFAULT '',
    member_id INT DEFAULT 0,
    donor VARCHAR(128) DEFAULT '',
    donor_public INT DEFAULT 1,
    status VARCHAR(16) DEFAULT 'pending',
    submitted_by INT DEFAULT 0,
    submitted_by_name VARCHAR(64) DEFAULT '',
    reviewer_by INT DEFAULT 0,
    reviewer_name VARCHAR(64) DEFAULT '',
    reason VARCHAR(512) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    reviewed_at DATETIME
);
CREATE INDEX IF NOT EXISTS idx_account_entries_book ON account_entries (book_id, status);
CREATE INDEX IF NOT EXISTS idx_account_entries_pending ON account_entries (status, id);

-- 功德碑：可存在多个，各自独立配置（碑额/门槛/每列人数/数字写法/样式/金额/落款）
CREATE TABLE IF NOT EXISTS merit_steles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name VARCHAR(128) DEFAULT '',
    book_id INT DEFAULT 0,
    title VARCHAR(160) DEFAULT '',
    threshold REAL DEFAULT 0,
    per_column INT DEFAULT 12,
    numeral VARCHAR(16) DEFAULT 'arabic',
    style VARCHAR(16) DEFAULT 'stone',
    border VARCHAR(16) DEFAULT 'none',
    show_amount INT DEFAULT 1,
    footer VARCHAR(255) DEFAULT '',
    created_by INT DEFAULT 0,
    created_by_name VARCHAR(64) DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS geocode_cache (
    place TEXT PRIMARY KEY,
    lng REAL DEFAULT 0,
    lat REAL DEFAULT 0,
    provider VARCHAR(16) DEFAULT '',
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

INSERT OR IGNORE INTO settings (key, value) VALUES ('family_name', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('family_surname', '');
-- 外姓入谱开关（外姓同宗）：默认关。开=成员姓氏可自由填写/修改，不再强制本族姓
INSERT OR IGNORE INTO settings (key, value) VALUES ('allow_foreign_surname', '0');
-- 固定初始密码开关：默认关。开=新建用户/自动建号用 settings.fixed_initial_password 作初始密码
INSERT OR IGNORE INTO settings (key, value) VALUES ('use_fixed_initial_password', '0');
-- 局域网自动发现（mDNS）开关：默认关。开=在局域网广播 5353/UDP（仅 IPv4），供手机 App 自动发现本服务
INSERT OR IGNORE INTO settings (key, value) VALUES ('mdns_enabled', '0');
INSERT OR IGNORE INTO settings (key, value) VALUES ('tanghao', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('junwang', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('zuji', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('shizu_name', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('shizu_bio', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('shiqianzu_name', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('shiqianzu_place', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('ai_assistant_enabled', '0');
INSERT OR IGNORE INTO settings (key, value) VALUES ('ai_provider', 'local');
INSERT OR IGNORE INTO settings (key, value) VALUES ('ai_base_url', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('ai_model', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('ai_api_key', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('ai_max_tokens', '2048');
INSERT OR IGNORE INTO settings (key, value) VALUES ('ai_timeout_sec', '180');
INSERT OR IGNORE INTO settings (key, value) VALUES ('ai_path', '');
INSERT OR IGNORE INTO settings (key, value) VALUES ('biography_criteria', '');
INSERT OR REPLACE INTO settings (key, value) VALUES ('version', '1.4.9');
INSERT OR IGNORE INTO settings (key, value) VALUES ('deployed_at', CAST(strftime('%s','now') AS TEXT));
INSERT OR IGNORE INTO settings (key, value) VALUES ('account_enabled', '0');
INSERT OR IGNORE INTO settings (key, value) VALUES ('account_submitters', '[]');
INSERT OR IGNORE INTO settings (key, value) VALUES ('account_fund_base', '0');
-- db_instance_id 由应用层首次启动时用 crypto/rand 生成真 UUID，此处不预置
-- 常用外键/排序索引（放在所有建表/迁移之后，避免索引引用尚未补上的列）
CREATE INDEX IF NOT EXISTS idx_members_father   ON members (father_id);
CREATE INDEX IF NOT EXISTS idx_members_gen      ON members (generation, id);
CREATE INDEX IF NOT EXISTS idx_members_branch   ON members (branch_id);
CREATE INDEX IF NOT EXISTS idx_spouses_member   ON spouses (member_id);
CREATE INDEX IF NOT EXISTS idx_attachments_member ON attachments (member_id);
CREATE INDEX IF NOT EXISTS idx_member_bio_entries_member ON member_bio_entries (member_id, sort_order, id);
CREATE INDEX IF NOT EXISTS idx_spouse_bio_entries_spouse ON spouse_bio_entries (spouse_id, sort_order, id);

`
	_, err := database.Exec(schema)
	if err != nil {
		return err
	}

	// 安全迁移：给旧表添加新列（忽略已存在的列）
	alterStatements := []string{
		`ALTER TABLE spouses ADD COLUMN zi VARCHAR(32) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN hao VARCHAR(32) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN native_place VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN current_place VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN burial_place VARCHAR(128) DEFAULT ''`,
		// 微信采集：审核通过后回写成员 id（交叉比对/确认时定位成员用）
		`ALTER TABLE collect_submissions ADD COLUMN result_member_id INT DEFAULT 0`,
		// 微信采集：房支（id + 名称文本都存，防重名房支；branch_key 为防重复/比对用的消歧键）
		`ALTER TABLE collect_submissions ADD COLUMN branch_id INT DEFAULT 0`,
		`ALTER TABLE collect_submissions ADD COLUMN branch VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE collect_submissions ADD COLUMN branch_key VARCHAR(128) DEFAULT ''`,
		// 微信采集亲属自述：自述人房支 + 对方所属房支（缺省继承自述人房支）
		`ALTER TABLE collect_relatives ADD COLUMN owner_branch VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE collect_relatives ADD COLUMN branch_id INT DEFAULT 0`,
		`ALTER TABLE collect_relatives ADD COLUMN branch VARCHAR(128) DEFAULT ''`,
		// 葬地坐标（成员/配偶各自独立；0=未打点）。与 burial_place 同实体，导出/导入一并带上。
		`ALTER TABLE members ADD COLUMN burial_lng REAL DEFAULT 0`,
		`ALTER TABLE members ADD COLUMN burial_lat REAL DEFAULT 0`,
		`ALTER TABLE spouses ADD COLUMN burial_lng REAL DEFAULT 0`,
		`ALTER TABLE spouses ADD COLUMN burial_lat REAL DEFAULT 0`,
		`ALTER TABLE members ADD COLUMN surname VARCHAR(16) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN given_name VARCHAR(64) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN birth_era VARCHAR(32) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN death_era VARCHAR(32) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN surname VARCHAR(16) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN given_name VARCHAR(64) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN birth_era VARCHAR(32) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN death_era VARCHAR(32) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN remark VARCHAR(256) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN mother_spouse_id INT DEFAULT 0`,
		`ALTER TABLE spouses ADD COLUMN portrait VARCHAR(512) DEFAULT ''`,
		`ALTER TABLE attachments ADD COLUMN spouse_id INT DEFAULT 0`,
		`ALTER TABLE members ADD COLUMN birth_calendar VARCHAR(8) DEFAULT 'solar'`,
		`ALTER TABLE spouses ADD COLUMN birth_calendar VARCHAR(8) DEFAULT 'solar'`,
		`ALTER TABLE members ADD COLUMN former_name VARCHAR(256) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN branch_id INT DEFAULT 0`,
		`ALTER TABLE members ADD COLUMN occupation VARCHAR(64) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN education VARCHAR(64) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN occupation VARCHAR(64) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN education VARCHAR(64) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN biography TEXT DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN phone VARCHAR(20) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN dna_haploid VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN dna_diploid VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN dna_mito VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE edit_drafts ADD COLUMN changes TEXT DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN record_type VARCHAR(8) DEFAULT '内纪'`,
		`ALTER TABLE members ADD COLUMN current_place VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN phone VARCHAR(20) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN dna_code VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN dna_type VARCHAR(8) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN dna_haploid VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN dna_diploid VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN dna_mito VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE operation_logs ADD COLUMN ip VARCHAR(64) DEFAULT ''`,
		`ALTER TABLE account_books ADD COLUMN is_pinned INT DEFAULT 0`,
		`ALTER TABLE account_books ADD COLUMN book_type VARCHAR(16) DEFAULT 'project'`,
		`ALTER TABLE account_books ADD COLUMN merit_title VARCHAR(160) DEFAULT ''`,
		`ALTER TABLE account_books ADD COLUMN merit_threshold REAL DEFAULT 0`,
		`ALTER TABLE account_books ADD COLUMN merit_numeral VARCHAR(16) DEFAULT 'arabic'`,
		`ALTER TABLE account_books ADD COLUMN merit_show_amount INT DEFAULT 1`,
		`ALTER TABLE account_books ADD COLUMN merit_footer VARCHAR(255) DEFAULT ''`,
		// 账目「捐款人姓名」：自定义输入直接存文本；选了族内成员则存成员姓名快照
		// （member_id 仍为准，快照用于成员被删除后兜底显示）。老库只有 member_id → 下面回填。
		`ALTER TABLE account_entries ADD COLUMN donor VARCHAR(128) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN no_heir TINYINT DEFAULT 0`,
		// 多媒体素材归属：0＝总谱；>0＝某房支 id（旧记录无此列 → 迁移后默认 0＝总谱，仍可见）
		`ALTER TABLE media_assets ADD COLUMN branch_id INT DEFAULT 0`,
		`ALTER TABLE members ADD COLUMN lost_contact TINYINT DEFAULT 0`,
		// 兼祧子女归属（生父线 / 嗣父线）；老数据为空 = 不分线、按原单线显示
		`ALTER TABLE members ADD COLUMN lineage_side VARCHAR(8) DEFAULT ''`,
		// 兼祧子女「按房」归属：0＝本生/生父房；>0＝指向 member_adoptions.id（该子女父亲那一房）。
		// 老数据为 0，仍按 lineage_side 老口径（空/生父→本房，嗣父→主嗣父房）兼容显示。
		`ALTER TABLE members ADD COLUMN lineage_adoption_id INT DEFAULT 0`,
		`ALTER TABLE member_adoptions ADD COLUMN mother_id INT DEFAULT 0`,
		// 嗣母/养母多为嗣父的配偶（spouses 行，不是 members 行）：单独存配偶 id，
		// 旧版误把配偶 id 写进 mother_id，详情联表 members 显示成无关男性
		`ALTER TABLE member_adoptions ADD COLUMN mother_spouse_id INT DEFAULT 0`,
		// 出继/入继：生父在谱外时记文本（如「城东王氏 王某某」）
		`ALTER TABLE members ADD COLUMN birth_father_text VARCHAR(128) DEFAULT ''`,
		// 时辰（子丑寅…亥，空=不详）与卒日历标识（lunar/solar，决定详情页与行傳按哪种历显示）
		`ALTER TABLE members ADD COLUMN birth_hour VARCHAR(8) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN death_hour VARCHAR(8) DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN death_calendar VARCHAR(8) DEFAULT 'lunar'`,
		`ALTER TABLE spouses ADD COLUMN birth_hour VARCHAR(8) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN death_hour VARCHAR(8) DEFAULT ''`,
		`ALTER TABLE spouses ADD COLUMN death_calendar VARCHAR(8) DEFAULT 'lunar'`,
		// 婚姻状态：''=未填（有卒年则自动推断丧偶），在婚/丧偶/离婚/改嫁/未详
		`ALTER TABLE spouses ADD COLUMN marital_status VARCHAR(16) DEFAULT ''`,
		// 婚次（第 N 任）；老数据回填见 migrateSpouseOrder
		`ALTER TABLE spouses ADD COLUMN sort_order INT DEFAULT 0`,
		// 女儿配偶的「入赘 / 女婿」标记：''=未标（老数据不显示标签）/ 入赘 / 女婿（仅女性成员的配偶有意义）
		`ALTER TABLE spouses ADD COLUMN son_in_law_type VARCHAR(16) DEFAULT ''`,
		// 配偶↔族内成员关联：建表语句里的列对存量库不生效（CREATE TABLE IF NOT EXISTS
		// 是空操作），各配偶查询会因缺列报错被吞、配偶整批不显示。必须走 ALTER 补列。
		`ALTER TABLE spouses ADD COLUMN linked_member_id INT DEFAULT 0`,
		`ALTER TABLE merit_steles ADD COLUMN border VARCHAR(16) DEFAULT 'none'`,
		// 祠宇志 / 茔墓志：在既有 cemeteries（「祠堂与祖茔」共用表）上扩展，
		// 不建平行主表；旧行 kind 留空（未分类，不猜），CultureView「祠墓」tab 仍照旧列出。
		// 注意 SQLite 限制：ADD COLUMN 的默认值必须是常量 → updated_at 用 VARCHAR 由 handler 写入。
		`ALTER TABLE cemeteries ADD COLUMN kind VARCHAR(8) DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN shrine_type VARCHAR(16) DEFAULT '祠堂'`,
		`ALTER TABLE cemeteries ADD COLUMN lng REAL DEFAULT 0`,
		`ALTER TABLE cemeteries ADD COLUMN lat REAL DEFAULT 0`,
		`ALTER TABLE cemeteries ADD COLUMN architecture TEXT DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN spirit_layout TEXT DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN ritual TEXT DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN photos TEXT DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN plan_images TEXT DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN sort_order INT DEFAULT 0`,
		`ALTER TABLE cemeteries ADD COLUMN member_id INT DEFAULT NULL`,
		`ALTER TABLE cemeteries ADD COLUMN owner_name VARCHAR(64) DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN generation INT DEFAULT 0`,
		`ALTER TABLE cemeteries ADD COLUMN birth VARCHAR(32) DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN death VARCHAR(32) DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN epitaph TEXT DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN mountain_orientation VARCHAR(64) DEFAULT ''`,
		`ALTER TABLE cemeteries ADD COLUMN updated_at VARCHAR(32) DEFAULT ''`,
		// 楹联匾额加「类型」：匾额 / 对联 / 其他（老数据留空＝未分类，不猜）
		`ALTER TABLE shrine_couplets ADD COLUMN kind VARCHAR(16) DEFAULT ''`,
	}
	for _, stmt := range alterStatements {
		database.Exec(stmt) // 忽略错误（列已存在等情况）
	}

	// 账目「捐款人姓名」快照回填（幂等）：老库只有 member_id 的账目 → 用成员姓名补快照；
	// 只补空值，不覆盖已保存的自定义文本 / 既有快照；成员已删除的保持空（前端按成员已删兜底）。
	database.Exec(`UPDATE account_entries SET donor = COALESCE((SELECT m.name FROM members m WHERE m.id = account_entries.member_id), '')
		WHERE COALESCE(donor, '') = '' AND COALESCE(member_id, 0) > 0`)

	// 配偶婚次回填（幂等）：老库 sort_order 全为 0 → 按既有显示顺序（正配→继配→侧室→id）
	// 回填 1..N，保证升级后配偶显示顺序与改前完全一致；以后新增配偶取 max+1。
	migrateSpouseOrder(database)
	// 名分优先规范（幂等）：排序键 = (名分 正配→继配→侧室→其它, 婚次, id)，
	// 把每个成员的配偶婚次统一重编 1..N；只修正与名分规则冲突的旧编号
	// （例如旧版允许继配排第 1 任、正配排第 2 任 → 正配回到第 1）。
	normalizeSpouseOrder(database)

	// 配偶↔成员关联：只建索引，不启动回填改老数据；读取时按互证规则归一。
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_spouses_linked ON spouses (linked_member_id)`)

	// 注意：曾经有过一次性迁移（settings.birth_calendar_migrated）把全库
	// birth_calendar/death_calendar 的 ''/solar 统一改成 lunar；这会擅自改写属主的既有库，
	// 且让所有日期显示口径突然变成农历。现已移除：升级不改任何既有日期值，
	// 日期显示口径由 settings.date_display_mode（auto/solar/lunar，默认 auto）控制。
	//
	// 三态设置迁移（幂等）：老库只有旧键 date_display_lunar（0/1）；
	// 1/true → date_display_mode=lunar，0/无 → auto，避免升级后行为突变。
	migrateDateDisplayMode(database)

	// 过继/收养关系（嗣父、养父，可多个）：一人可有多条（兼祧＝多个嗣父）
	database.Exec(`CREATE TABLE IF NOT EXISTS member_adoptions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		member_id INTEGER NOT NULL,
		father_id INTEGER DEFAULT 0,
		father_text VARCHAR(128) DEFAULT '',
		kind VARCHAR(16) DEFAULT '嗣父',
		mother_id INTEGER DEFAULT 0,
		mother_spouse_id INTEGER DEFAULT 0,
		note VARCHAR(255) DEFAULT '',
		sort_order INTEGER DEFAULT 0
	)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_member_adoptions_member ON member_adoptions (member_id, sort_order)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_member_adoptions_father ON member_adoptions (father_id)`)
	// 子女手动长幼顺序（详情页拖动保存，按父/母上下文分别存）
	database.Exec(`CREATE TABLE IF NOT EXISTS member_child_order (
		parent_id INTEGER NOT NULL,
		child_id INTEGER NOT NULL,
		sort_order INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (parent_id, child_id)
	)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_member_child_order_parent ON member_child_order (parent_id, sort_order)`)
	// 旧数据迁移（幂等）：把老的单个 foster_father_id 灌进新表，之后一律以新表为准
	database.Exec(`INSERT INTO member_adoptions (member_id, father_id, kind, sort_order)
		SELECT id, foster_father_id, '嗣父', 0 FROM members
		WHERE COALESCE(foster_father_id,0) > 0
		  AND NOT EXISTS (SELECT 1 FROM member_adoptions a WHERE a.member_id = members.id)`)
	// 嗣母脏数据修复（仅确定的那类，幂等）：旧版编辑页把「嗣父配偶」的 spouses.id 写进了
	// mother_id，详情按 members.id 联表就显示成无关男性。仅当 mother_id 恰好是嗣父本人的
	// 配偶行、且不是女性成员 id 时挪到 mother_spouse_id；其它不确定的行不迁，读取时归一。
	database.Exec(`UPDATE member_adoptions SET mother_spouse_id = mother_id, mother_id = 0
		WHERE COALESCE(mother_id,0) > 0 AND COALESCE(mother_spouse_id,0) = 0
		  AND EXISTS (SELECT 1 FROM spouses s WHERE s.id = member_adoptions.mother_id AND s.member_id = member_adoptions.father_id)
		  AND NOT EXISTS (SELECT 1 FROM members mo WHERE mo.id = member_adoptions.mother_id AND mo.gender = 2)`)

	// 祠宇志/茔墓志图片迁移（幂等）：旧「祠墓」只有单张 photo，把它回填成 photos JSON 数组，
	// 老数据在祠宇志/茔墓志里也能看到那张图；photo 列本身保留不动（CultureView 仍按单图渲染）。
	database.Exec(`UPDATE cemeteries SET photos = '["' || photo || '"]'
		WHERE COALESCE(photos,'') = '' AND COALESCE(photo,'') <> ''`)

	// kind 索引：必须在上面 ALTER 补完 kind 列之后建（老库执行 schema 时还没有这一列）
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_cemeteries_kind ON cemeteries (kind, sort_order)`)

	// 功德碑「多碑化」迁移：首次创建 merit_steles 时，把旧的「账本内嵌功德碑配置」迁出为独立记录
	var steleCount int
	if database.QueryRow(`SELECT COUNT(*) FROM merit_steles`).Scan(&steleCount) == nil && steleCount == 0 {
		if rows, err := database.Query(`SELECT id, COALESCE(title,''), COALESCE(merit_title,''), COALESCE(merit_threshold,0),
			COALESCE(merit_numeral,'arabic'), COALESCE(merit_show_amount,1), COALESCE(merit_footer,'')
			FROM account_books WHERE book_type = 'donation' ORDER BY id ASC`); err == nil {
			type mrec struct {
				id    int64
				title string
				mt    string
				mr    float64
				mn    string
				ms    int
				mf    string
			}
			var recs []mrec
			for rows.Next() {
				var r mrec
				if rows.Scan(&r.id, &r.title, &r.mt, &r.mr, &r.mn, &r.ms, &r.mf) == nil {
					recs = append(recs, r)
				}
			}
			rows.Close()
			for _, r := range recs {
				name := r.title
				if name == "" {
					name = "功德碑"
				}
				database.Exec(`INSERT INTO merit_steles (name, book_id, title, threshold, per_column, numeral, style, show_amount, footer)
					VALUES (?,?,?,?,?,?,?,?,?)`, name, r.id, r.mt, r.mr, 12, r.mn, "stone", r.ms, r.mf)
			}
		}
	}

	// 功德碑「框/字拆分」迁移：旧耦合 style（含纹样）拆为 style(配色)+border(纹样)
	database.Exec(`UPDATE merit_steles SET border='huiwen', style='stone' WHERE style='huiwen'`)
	database.Exec(`UPDATE merit_steles SET border='wan', style='stone' WHERE style='wan'`)
	database.Exec(`UPDATE merit_steles SET border='yun', style='stone' WHERE style='cloud'`)
	database.Exec(`UPDATE merit_steles SET border='none', style='gold' WHERE style='dragon'`)

	// 功德碑「边框款系细分」迁移：旧纹样名 → 新款系键（回纹细分/万字细分/祥云）
	database.Exec(`UPDATE merit_steles SET border='hui2' WHERE border='huiwen'`)
	database.Exec(`UPDATE merit_steles SET border='wan1' WHERE border='wan'`)

	// 功德碑「边框精简」迁移：仅保留 回纹·单线(hui1)/回纹·带框线(hui2)，其余款系归并
	database.Exec(`UPDATE merit_steles SET border='hui2' WHERE border IN ('hui3','yun')`)
	database.Exec(`UPDATE merit_steles SET border='hui1' WHERE border IN ('wan1','wan2','wan3','wan4','wan5','wan6','wan7','wan8')`)
	database.Exec(`UPDATE merit_steles SET border='none' WHERE border NOT IN ('none','hui1','hui2')`)

	// 房支层级化迁移：branches 增加 上级/路径/层级/名讳，并把「名称全局唯一」改为「同一上级下唯一」
	brCols := map[string]bool{}
	if rs, err := database.Query(`PRAGMA table_info(branches)`); err == nil {
		for rs.Next() {
			var cid, notnull, pk int
			var name, ctype string
			var dflt sql.NullString
			if rs.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil {
				brCols[name] = true
			}
		}
		rs.Close()
	}
	if !brCols["parent_id"] {
		// 旧表 name 是全局唯一约束，SQLite 无法直接去掉 → 重建表
		database.Exec(`CREATE TABLE branches_new (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name VARCHAR(64) NOT NULL,
			subtitle VARCHAR(64) DEFAULT '',
			parent_id INTEGER DEFAULT 0,
			path VARCHAR(255) DEFAULT '',
			level INTEGER DEFAULT 1,
			sort_order INT DEFAULT 0,
			remark VARCHAR(256) DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`)
		database.Exec(`INSERT INTO branches_new (id, name, parent_id, path, level, sort_order, remark, created_at)
			SELECT id, name, 0, CAST(id AS TEXT), 1, sort_order, remark, created_at FROM branches`)
		database.Exec(`DROP TABLE branches`)
		database.Exec(`ALTER TABLE branches_new RENAME TO branches`)
	}
	// 保底列（兼容中间版本/异常情况）
	database.Exec(`ALTER TABLE branches ADD COLUMN subtitle VARCHAR(64) DEFAULT ''`)
	database.Exec(`ALTER TABLE branches ADD COLUMN parent_id INTEGER DEFAULT 0`)
	database.Exec(`ALTER TABLE branches ADD COLUMN path VARCHAR(255) DEFAULT ''`)
	database.Exec(`ALTER TABLE branches ADD COLUMN level INTEGER DEFAULT 1`)
	database.Exec(`UPDATE branches SET path = CAST(id AS TEXT) WHERE path IS NULL OR path = ''`)
	database.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS ux_branches_parent_name ON branches(parent_id, name)`)

	// 房支数据迁移：从旧 members.branch 文本去重生成 branches，并回填 branch_id。
	// 层级化后同名房支可存在于不同上级下，成员 branch 文本多为短名：
	// 任意层级已有同名房支时绝不新建顶层副本；回填只补 branch_id=0 且
	// 短名唯一匹配者，绝不覆盖已有的有效 branch_id（否则二层成员会被
	// 按短名搬到新建的一层同名房支）。已搬走的数据不在此自动搬回。
	database.Exec(`INSERT INTO branches (name, sort_order)
		SELECT DISTINCT TRIM(m.branch), 0 FROM members m
		WHERE m.branch IS NOT NULL AND TRIM(m.branch) <> ''
		  AND NOT EXISTS (SELECT 1 FROM branches b WHERE b.name = TRIM(m.branch))`)
	database.Exec(`UPDATE members SET branch_id = (SELECT b.id FROM branches b WHERE b.name = TRIM(members.branch))
		WHERE COALESCE(branch_id, 0) = 0
		  AND branch IS NOT NULL AND TRIM(branch) <> ''
		  AND (SELECT COUNT(*) FROM branches b WHERE b.name = TRIM(members.branch)) = 1`)
	// 归一化：branch 文本与所属房支同名时去掉首尾空格；文本与房支名不一致时不动
	database.Exec(`UPDATE members SET branch = (SELECT b.name FROM branches b WHERE b.id = members.branch_id)
		WHERE branch_id > 0 AND TRIM(COALESCE(branch, '')) = (SELECT b.name FROM branches b WHERE b.id = members.branch_id)`)

	// 性别修复（一次性幂等）：旧版「传代树」把「女」写成了 gender=0（应为 2），
	// 这些成员在别的页面显示成「男」、统计里男女都漏算 → 统一修正为 2=女。
	// 后端其它入口只会写 1/2（导入、默认值都是 1），所以 0 只可能来自那条旧写路径。
	database.Exec(`UPDATE members SET gender = 2 WHERE gender = 0 OR gender IS NULL`)

	// 生平条目迁移：把旧 members.biography 文本一次性转为首条「生平」条目（仅当该成员尚无条目时）
	database.Exec(`INSERT INTO member_bio_entries (member_id, title, content, sort_order)
		SELECT id, '生平', biography, 0 FROM members
		WHERE COALESCE(biography,'') <> ''
		  AND NOT EXISTS (SELECT 1 FROM member_bio_entries e WHERE e.member_id = members.id)`)

	// 配偶生平条目迁移：把旧 spouses.biography 文本一次性转为首条「生平」条目（仅当该配偶尚无条目时）
	database.Exec(`INSERT INTO spouse_bio_entries (spouse_id, title, content, sort_order)
		SELECT id, '生平', biography, 0 FROM spouses
		WHERE COALESCE(biography,'') <> ''
		  AND NOT EXISTS (SELECT 1 FROM spouse_bio_entries e WHERE e.spouse_id = spouses.id)`)

	// 历史数据补齐农历：只有公历（或只有年份）的先辈，按农历补生/殁的农历、干支、年号
	backfillLunarInfo(database)

	return nil
}

// migrateSpouseOrder 配偶婚次（sort_order）幂等回填：
// 只处理 sort_order<=0 的行（老库/CSV/GEDCOM 等没有婚次的记录），按既有显示顺序
// （正配→继配→侧室→其它，再按 id）追加到该成员已有最大婚次之后。
// 已有婚次的行不动；回填后显示顺序与改前一致（老数据回归）。
func migrateSpouseOrder(database *sql.DB) {
	maxByMember := map[int64]int{}
	if rows, err := database.Query(`SELECT member_id, COALESCE(MAX(sort_order),0) FROM spouses GROUP BY member_id`); err == nil {
		for rows.Next() {
			var mid int64
			var mx int
			if rows.Scan(&mid, &mx) == nil {
				maxByMember[mid] = mx
			}
		}
		rows.Close()
	}
	type upd struct {
		id    int64
		order int
	}
	var ups []upd
	rows, err := database.Query(`SELECT id, member_id FROM spouses
		WHERE COALESCE(sort_order,0) <= 0
		ORDER BY member_id,
			CASE type WHEN '正配' THEN 1 WHEN '继配' THEN 2 WHEN '繼配' THEN 2
			          WHEN '侧室' THEN 3 WHEN '側室' THEN 3 ELSE 4 END, id`)
	if err != nil {
		return
	}
	for rows.Next() {
		var id, mid int64
		if rows.Scan(&id, &mid) != nil {
			continue
		}
		n := maxByMember[mid] + 1
		maxByMember[mid] = n
		ups = append(ups, upd{id, n})
	}
	rows.Close()
	for _, u := range ups {
		database.Exec(`UPDATE spouses SET sort_order=? WHERE id=?`, u.order, u.id)
	}
}

// normalizeSpouseOrder 名分优先规范（幂等）：
// 配偶排序键 = (名分：正配→继配→侧室→其它, 婚次 sort_order, id)，按这个顺序把每个成员的
// 配偶婚次统一重编为 1..N；只在与规范不一致时写回（正常老数据不动）。
//
// 主要修的是旧版遗留的冲突编号：旧版允许继配被上移到第 1 任（如 继配 sort_order=1、
// 正配 sort_order=2）；升级后正配必须回到第 1 任，继配顺延到第 2 任。
func normalizeSpouseOrder(database *sql.DB) {
	type upd struct {
		id    int64
		order int
	}
	rows, err := database.Query(`SELECT id, member_id FROM spouses
		ORDER BY member_id,
			CASE type WHEN '正配' THEN 1 WHEN '原配' THEN 1 WHEN '继配' THEN 2 WHEN '繼配' THEN 2
			          WHEN '侧室' THEN 3 WHEN '側室' THEN 3 ELSE 4 END,
			CASE WHEN COALESCE(sort_order,0) > 0 THEN 0 ELSE 1 END,
			COALESCE(sort_order,0), id`)
	if err != nil {
		return
	}
	var ups []upd
	var curMember int64 = -1
	n := 0
	for rows.Next() {
		var id, mid int64
		if rows.Scan(&id, &mid) != nil {
			continue
		}
		if mid != curMember {
			curMember = mid
			n = 0
		}
		n++
		ups = append(ups, upd{id, n})
	}
	rows.Close()
	for _, u := range ups {
		database.Exec(`UPDATE spouses SET sort_order=? WHERE id=? AND COALESCE(sort_order,0)<>?`, u.order, u.id, u.order)
	}
}

// lunarFromGregorian 公历字符串（YYYY-MM-DD 或 YYYY）→ 农历/干支/年号；无法解析返回空
func lunarFromGregorian(g string) (string, string, string) {
	g = strings.TrimSpace(g)
	if g == "" {
		return "", "", ""
	}
	if t, err := time.Parse("2006-01-02", g); err == nil {
		info := lunar.FromGregorian(t.Year(), int(t.Month()), t.Day())
		return info.Lunar, info.Ganzhi, info.Era + info.EraYear
	}
	if y, err := strconv.Atoi(g); err == nil {
		info := lunar.FromGregorianYear(y)
		return "", "", info.Era + info.EraYear
	}
	return "", "", ""
}

// backfillLunarInfo 历史数据补齐：生/殁只填了公历、农历/干支/年号全空时，按农历推算回写。
// 幂等：已有农历数据的一律不动；只补全空。
func backfillLunarInfo(database *sql.DB) {
	for _, tbl := range []string{"members", "spouses"} {
		rows, err := database.Query(`SELECT id, COALESCE(birth_gregorian,''), COALESCE(death_gregorian,''),
			COALESCE(birth_lunar,''), COALESCE(birth_ganzhi,''), COALESCE(birth_era,''),
			COALESCE(death_lunar,''), COALESCE(death_ganzhi,''), COALESCE(death_era,'') FROM ` + tbl)
		if err != nil {
			continue
		}
		type rec struct {
			id                       int64
			bl, bgz, be, dl, dgz, de string
			changed                  bool
		}
		var ups []rec
		for rows.Next() {
			var id int64
			var bg, dg string
			var r rec
			if err := rows.Scan(&id, &bg, &dg, &r.bl, &r.bgz, &r.be, &r.dl, &r.dgz, &r.de); err != nil {
				continue
			}
			r.id = id
			if r.bl == "" && r.bgz == "" && r.be == "" {
				if l, gz, e := lunarFromGregorian(bg); l != "" || e != "" {
					r.bl, r.bgz, r.be, r.changed = l, gz, e, true
				}
			}
			if r.dl == "" && r.dgz == "" && r.de == "" {
				if l, gz, e := lunarFromGregorian(dg); l != "" || e != "" {
					r.dl, r.dgz, r.de, r.changed = l, gz, e, true
				}
			}
			if r.changed {
				ups = append(ups, r)
			}
		}
		rows.Close()
		for _, r := range ups {
			database.Exec(`UPDATE `+tbl+` SET birth_lunar=?, birth_ganzhi=?, birth_era=?, death_lunar=?, death_ganzhi=?, death_era=? WHERE id=?`,
				r.bl, r.bgz, r.be, r.dl, r.dgz, r.de, r.id)
		}
	}
}

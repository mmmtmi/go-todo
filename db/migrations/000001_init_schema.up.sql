CREATE TABLE IF NOT EXISTS users (
  id   VARCHAR(64) PRIMARY KEY,
  name VARCHAR(255) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS todos (
  id         INT PRIMARY KEY AUTO_INCREMENT,
  text       VARCHAR(255) NOT NULL,
  done       TINYINT(1) NOT NULL DEFAULT 0,
  user_id    VARCHAR(64) NOT NULL,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  CONSTRAINT fk_todos_user FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE INDEX idx_todos_user ON todos(user_id);

-- 1) 必要な列を追加（最初は NULL 可で追加して、後で埋めてから NOT NULL にする）
ALTER TABLE users
  ADD COLUMN IF NOT EXISTS email VARCHAR(255) NULL,
  ADD COLUMN IF NOT EXISTS password_hash VARCHAR(100) NULL;

-- 2) 既にゴミ列があるなら掃除（typoの passwoed_hash など）
ALTER TABLE users
  DROP COLUMN IF EXISTS passwoed_hash;

-- 3) シード用に u1 を埋める（開発用）
--    まだハッシュが無ければ入れる。bcryptハッシュはアプリから入れるのが確実だけど、
--    ひとまずemailだけ埋めて、アプリ側 seedUser() に任せてもOK。
UPDATE users
  SET name = COALESCE(name, 'Alice'),
      email = 'alice@example.com'
WHERE id = 'u1' AND (email IS NULL OR email = '');

-- 4) NULL行は掃除（もし使っていないなら）
DELETE FROM users WHERE email IS NULL OR password_hash IS NULL;

-- 5) 制約を付与（以後 “空のユーザー” は生成不可に）
ALTER TABLE users
  MODIFY email VARCHAR(255) NOT NULL,
  MODIFY password_hash VARCHAR(100) NOT NULL;

-- 6) email にユニーク制約（すでにあればスキップ）
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON users(email);

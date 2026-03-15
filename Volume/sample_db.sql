-- Adminer PostgreSQL dump

SET client_encoding = 'UTF8';
SET timezone = '+00:00';
SET standard_conforming_strings = on;

-- Таблица пользователей
DROP TABLE IF EXISTS users;
CREATE TABLE users (
    id UUID PRIMARY KEY,
    username VARCHAR(255),
    password_hash VARCHAR(255) NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    is_active BOOLEAN DEFAULT true,
    user_role VARCHAR(50) DEFAULT 'user'
);
-- Заполним тестовых юзеров
INSERT INTO users (id, username, password_hash, created_at, updated_at) VALUES
  -- Пароли: 'password123' -> bcrypt хеш (используйте реальный хеш в продакшене)
  ('550e8400-e29b-41d4-a716-446655440001', 'johndoe', '$2a$10$N9qo8uLOickgx2ZMRZoMye9YvBw8L2j5Z1K6Jt3qJz7bMkK5YfH2S', NOW(), NOW()),
  ('550e8400-e29b-41d4-a716-446655440002', 'alice_smith', '$2a$10$N9qo8uLOickgx2ZMRZoMye9YvBw8L2j5Z1K6Jt3qJz7bMkK5YfH2S', NOW(), NOW()),
  ('550e8400-e29b-41d4-a716-446655440003', 'bob_developer', '$2a$10$N9qo8uLOickgx2ZMRZoMye9YvBw8L2j5Z1K6Jt3qJz7bMkK5YfH2S', NOW(), NOW()),
  ('550e8400-e29b-41d4-a716-446655440004', 'charlie_brown', '$2a$10$N9qo8uLOickgx2ZMRZoMye9YvBw8L2j5Z1K6Jt3qJz7bMkK5YfH2S', NOW(), NOW()),
  ('550e8400-e29b-41d4-a716-446655440005', 'diana_tech', '$2a$10$N9qo8uLOickgx2ZMRZoMye9YvBw8L2j5Z1K6Jt3qJz7bMkK5YfH2S', NOW(), NOW());

-- Таблица постов
DROP TABLE IF EXISTS posts;
CREATE TABLE posts (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  title TEXT NOT NULL,
  post_url TEXT,
  postbody TEXT,
  author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  category VARCHAR(50) NOT NULL,
  score INTEGER DEFAULT 0 NOT NULL,
  views INTEGER DEFAULT 0 NOT NULL,
  post_type VARCHAR(20) NOT NULL CHECK (post_type IN ('link', 'text')),
  upvote_percentage INTEGER DEFAULT 0 NOT NULL CHECK (upvote_percentage BETWEEN 0 AND 100),
  created_at TIMESTAMPTZ DEFAULT NOW() NOT NULL,
  -- updated_at TIMESTAMPTZ DEFAULT NOW() NOT NULL,
  
  -- Обеспечиваем, что для link-постов заполнен url, а для text-постов - text
  CONSTRAINT post_content_check CHECK (
    (post_type = 'link' AND (postbody IS NULL OR postbody = '')) OR
    (post_type = 'text' AND postbody IS NOT NULL AND postbody != '')
  )
);

-- Вставка тестовых постов
INSERT INTO posts (id, title, post_url, postbody, author_id, category, score, views, post_type, upvote_percentage, created_at) VALUES
  -- Link посты
  ('660e8400-e29b-41d4-a716-446655440101', 'Learning Go Programming Language', 'https://go.dev/doc/effective_go', NULL, '550e8400-e29b-41d4-a716-446655440001', 'programming', 42, 150, 'link', 85, NOW() - INTERVAL '2 days'),
  ('660e8400-e29b-41d4-a716-446655440102', 'Docker Compose Tutorial for Beginners', 'https://docs.docker.com/compose/', NULL, '550e8400-e29b-41d4-a716-446655440002', 'devops', 78, 230, 'link', 92, NOW() - INTERVAL '1 day'),
  ('660e8400-e29b-41d4-a716-446655440103', 'Understanding PostgreSQL Indexes', 'https://www.postgresql.org/docs/current/indexes.html', NULL, '550e8400-e29b-41d4-a716-446655440003', 'golang', 31, 89, 'link', 72, NOW() - INTERVAL '3 hours'),
  
  -- Text посты
  ('660e8400-e29b-41d4-a716-446655440104', 'My Experience with Microservices Architecture', NULL, 'After working with microservices for 2 years, I''ve learned several important lessons about distributed systems...', '550e8400-e29b-41d4-a716-446655440004', 'webdev', 127, 540, 'text', 94, NOW() - INTERVAL '5 days'),
  ('660e8400-e29b-41d4-a716-446655440105', 'Ask: What are your favorite Go libraries?', NULL, 'I''m starting a new Go project and looking for recommendations for must-have libraries. What are your favorites for web development, testing, and database access?', '550e8400-e29b-41d4-a716-446655440005', 'golang', 56, 210, 'text', 78, NOW() - INTERVAL '12 hours'),
  ('660e8400-e29b-41d4-a716-446655440106', 'The Future of Web Development in 2024', NULL, 'With the rise of WebAssembly, edge computing, and AI integration, web development is evolving rapidly. Here are my predictions...', '550e8400-e29b-41d4-a716-446655440001', 'webdev', 89, 320, 'text', 88, NOW() - INTERVAL '8 hours');


-- Таблица комментариев
DROP TABLE IF EXISTS comments;
CREATE TABLE comments (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
  author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  body TEXT NOT NULL,
  created_at TIMESTAMPTZ DEFAULT NOW() NOT NULL
);

-- Таблица голосов (лайков/дизлайков)
DROP TABLE IF EXISTS votes;
CREATE TABLE votes (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  vote_value INTEGER NOT NULL CHECK (vote_value IN (-1, 0, 1)),
  created_at TIMESTAMPTZ DEFAULT NOW() NOT NULL,
  updated_at TIMESTAMPTZ DEFAULT NOW() NOT NULL,
  
  -- Один пользователь может проголосовать за пост только один раз
  UNIQUE(post_id, user_id)
);

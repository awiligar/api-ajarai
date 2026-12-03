-- +goose Up
CREATE TABLE work_types (
  code TEXT PRIMARY KEY CHECK (code ~ '^[a-z][a-z0-9_]*$'),
  name JSONB NOT NULL,
  description JSONB NOT NULL,
  sort_order INT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT work_types_name_chk CHECK (is_i18n (name)),
  CONSTRAINT work_types_description_chk CHECK (is_i18n (description))
);

INSERT INTO work_types (code, name, description, sort_order) VALUES
  ('ai_training',
   '{"id":"Pelatihan AI","en":"AI training"}',
   '{"id":"Tugas RLHF dan pelatihan model AI.","en":"RLHF and AI model-training tasks."}', 10),
  ('data_annotation',
   '{"id":"Anotasi data","en":"Data annotation"}',
   '{"id":"Pelabelan teks, gambar, video, dan audio.","en":"Labeling text, images, video, and audio."}', 20),
  ('answer_rating',
   '{"id":"Penilaian jawaban","en":"Answer rating"}',
   '{"id":"Menilai dan mengurutkan respons AI.","en":"Rating and ranking AI responses."}', 30),
  ('content_writing',
   '{"id":"Penulisan konten","en":"Content writing"}',
   '{"id":"Menulis prompt dan jawaban referensi.","en":"Writing prompts and ideal responses."}', 40),
  ('transcription',
   '{"id":"Transkripsi","en":"Transcription"}',
   '{"id":"Mentranskripsikan audio dan video.","en":"Transcribing audio and video."}', 50),
  ('voice_recording',
   '{"id":"Perekaman suara","en":"Voice recording"}',
   '{"id":"Perekaman suara dan pengumpulan data ucapan.","en":"Voice acting and speech-data collection."}', 60),
  ('video_recording',
   '{"id":"Perekaman video","en":"Video recording"}',
   '{"id":"Perekaman video dan pengumpulan data visual.","en":"Filming and video-data collection."}', 70),
  ('translation',
   '{"id":"Penerjemahan","en":"Translation"}',
   '{"id":"Penerjemahan dan pekerjaan lokalisasi.","en":"Translation and localization work."}', 80),
  ('coding',
   '{"id":"Pemrograman","en":"Coding"}',
   '{"id":"Tinjauan kode, pembuatan kode, dan tugas perangkat lunak.","en":"Code review, code generation, and software tasks."}', 90),
  ('qa_testing',
   '{"id":"Pengujian QA","en":"QA testing"}',
   '{"id":"Pengujian kualitas keluaran AI dan konten digital.","en":"Quality testing of AI outputs and digital content."}', 100),
  ('red_teaming',
   '{"id":"Red teaming","en":"Red teaming"}',
   '{"id":"Pengujian adversarial dan evaluasi keamanan AI.","en":"Adversarial testing and AI security evaluation."}', 110),
  ('domain_expert_review',
   '{"id":"Tinjauan pakar bidang","en":"Domain expert review"}',
   '{"id":"Evaluasi oleh pakar hukum, medis, keuangan, STEM, dan bidang lain.","en":"Evaluation by legal, medical, finance, STEM, and other domain experts."}', 120),
  ('research',
   '{"id":"Riset","en":"Research"}',
   '{"id":"Riset bidang dan pemeriksaan fakta.","en":"Domain research and fact-checking."}', 130),
  ('data_engineering',
   '{"id":"Rekayasa data","en":"Data engineering"}',
   '{"id":"Pekerjaan rekayasa data, ilmu data, dan pembelajaran mesin.","en":"Data engineering, data science, and machine-learning work."}', 140),
  ('other',
   '{"id":"Lainnya","en":"Other"}',
   '{"id":"Pekerjaan yang tidak termasuk kategori lain.","en":"Work that does not fit another category."}', 150);

CREATE TABLE platform_work_types (
  platform_id UUID NOT NULL REFERENCES platforms (id) ON DELETE CASCADE,
  work_type_code TEXT NOT NULL REFERENCES work_types (code) ON UPDATE CASCADE ON DELETE RESTRICT,
  PRIMARY KEY (platform_id, work_type_code)
);

CREATE INDEX idx_platform_work_types_type ON platform_work_types (work_type_code);

INSERT INTO platform_work_types (platform_id, work_type_code)
SELECT platforms.id, work_type
FROM platforms
CROSS JOIN LATERAL unnest(platforms.work_types) AS work_types(work_type);

ALTER TABLE jobs
ADD CONSTRAINT jobs_platform_work_type_fk
FOREIGN KEY (platform_id, work_type)
REFERENCES platform_work_types (platform_id, work_type_code)
ON UPDATE CASCADE ON DELETE RESTRICT;

CREATE INDEX idx_jobs_work_type ON jobs (work_type);

ALTER TABLE platforms
DROP COLUMN work_types;

-- +goose Down
ALTER TABLE platforms
ADD COLUMN work_types TEXT[] NOT NULL DEFAULT '{}';

UPDATE platforms
SET work_types = COALESCE((
  SELECT array_agg(platform_work_types.work_type_code ORDER BY platform_work_types.work_type_code)
  FROM platform_work_types
  WHERE platform_work_types.platform_id = platforms.id
), '{}');

ALTER TABLE jobs
DROP CONSTRAINT jobs_platform_work_type_fk;

DROP INDEX idx_jobs_work_type;

DROP TABLE platform_work_types;
DROP TABLE work_types;

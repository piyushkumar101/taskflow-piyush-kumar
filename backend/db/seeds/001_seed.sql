INSERT INTO users (id, name, email, password_hash)
VALUES
    ('11111111-1111-1111-1111-111111111111', 'Test User', 'test@example.com', '$2a$12$C2l.C/Bbei2zjqX/BIMaG.XAXElIpxpKIlU8dinrA4CLyvIlEGKBi'),
    ('22222222-2222-2222-2222-222222222222', 'Alex Contributor', 'alex@example.com', '$2a$12$C2l.C/Bbei2zjqX/BIMaG.XAXElIpxpKIlU8dinrA4CLyvIlEGKBi')
ON CONFLICT (id) DO NOTHING;

INSERT INTO projects (id, name, description, owner_id)
VALUES
    ('33333333-3333-3333-3333-333333333333', 'TaskFlow Seed Project', 'Seeded project for reviewer testing', '11111111-1111-1111-1111-111111111111')
ON CONFLICT (id) DO NOTHING;

INSERT INTO tasks (id, title, description, status, priority, project_id, creator_id, assignee_id, due_date)
VALUES
    ('44444444-4444-4444-4444-444444444444', 'Draft API contract', 'Initial seeded todo task', 'todo', 'medium', '33333333-3333-3333-3333-333333333333', '11111111-1111-1111-1111-111111111111', '11111111-1111-1111-1111-111111111111', CURRENT_DATE + 3),
    ('55555555-5555-5555-5555-555555555555', 'Implement auth middleware', 'Seeded in-progress task', 'in_progress', 'high', '33333333-3333-3333-3333-333333333333', '11111111-1111-1111-1111-111111111111', '22222222-2222-2222-2222-222222222222', CURRENT_DATE + 5),
    ('66666666-6666-6666-6666-666666666666', 'Review Docker setup', 'Seeded done task', 'done', 'low', '33333333-3333-3333-3333-333333333333', '11111111-1111-1111-1111-111111111111', NULL, CURRENT_DATE + 7)
ON CONFLICT (id) DO NOTHING;

CREATE DATABASE IF NOT EXISTS panel;
USE panel;
CREATE OR REPLACE TABLE users (id INT PRIMARY KEY, uuid CHAR(36), username VARCHAR(191), email VARCHAR(191), password TEXT, root_admin TINYINT, use_totp TINYINT);
CREATE OR REPLACE TABLE servers (id INT PRIMARY KEY, uuid CHAR(36), owner_id INT, name VARCHAR(191));
CREATE OR REPLACE TABLE subusers (id INT PRIMARY KEY, user_id INT, server_id INT, permissions JSON);
INSERT INTO servers VALUES (1, 'aaaaaaaa-1111-4111-8111-111111111111', 1, 'Drift Night'), (2, 'bbbbbbbb-2222-4222-8222-222222222222', 1, 'Race Track');
INSERT INTO users VALUES
	(1, 'u1', 'boss', 'boss@mail.example', 'PASSWORD', 0, 0),
	(2, 'u2', 'admin', 'admin@mail.example', 'PASSWORD', 1, 0),
	(3, 'u3', 'helper', 'helper@mail.example', 'PASSWORD', 0, 0),
	(4, 'u4', 'stranger', 'stranger@mail.example', 'PASSWORD', 0, 0),
	(5, 'u5', 'twofactor', 'twofactor@mail.example', 'PASSWORD', 0, 1);
INSERT INTO subusers VALUES
	(1, 3, 1, '["control.console", "websocket.connect"]'),
	(2, 3, 2, '["control.console", "websocket.connect"]'),
	(3, 5, 1, '["control.console", "websocket.connect"]');
CREATE USER IF NOT EXISTS 'beamserv'@'%' IDENTIFIED BY 'playground';
GRANT SELECT (id, username, email, password, root_admin, use_totp) ON panel.users TO 'beamserv'@'%';
GRANT SELECT (id, uuid, owner_id) ON panel.servers TO 'beamserv'@'%';
GRANT SELECT (user_id, server_id, permissions) ON panel.subusers TO 'beamserv'@'%';

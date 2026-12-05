CREATE TABLE blocklist
(
    key       TEXT PRIMARY KEY NOT NULL, -- model.SongKey: normalized artist|name|charter.
    artist    TEXT             NOT NULL,
    name      TEXT             NOT NULL,
    charter   TEXT             NOT NULL DEFAULT '',
    reason    TEXT             NOT NULL,
    createdAt INTEGER          NOT NULL
);


CREATE TABLE libraries
(
    id              TEXT PRIMARY KEY NOT NULL,
    name            TEXT             NOT NULL,
    path            TEXT             NOT NULL,
    type            TEXT             NOT NULL,
    url             TEXT             NOT NULL DEFAULT '',
    shared          BOOLEAN          NOT NULL DEFAULT 0,
    token           TEXT             NOT NULL DEFAULT '',
    archivePath     TEXT             NOT NULL DEFAULT '',
    ip              TEXT             NOT NULL DEFAULT '',
    port            INTEGER          NOT NULL DEFAULT 0,
    serverID        TEXT             NOT NULL DEFAULT '', -- Set only on server libraries: the administering server.
    serverLibraryID TEXT             NOT NULL DEFAULT ''  -- The library's id on that server.
);

CREATE TABLE servers
(
    id    TEXT PRIMARY KEY NOT NULL,
    name  TEXT             NOT NULL,
    url   TEXT             NOT NULL,
    token TEXT             NOT NULL DEFAULT ''
);

CREATE TABLE settings
(
    key   TEXT PRIMARY KEY NOT NULL,
    value TEXT             NOT NULL
);

CREATE TABLE songs
(
    id                 TEXT PRIMARY KEY NOT NULL,
    libraryID          TEXT             NOT NULL,
    directory          TEXT             NOT NULL,
    artist             TEXT             NOT NULL,
    name               TEXT             NOT NULL,
    album              TEXT             NOT NULL DEFAULT '',
    genre              TEXT             NOT NULL DEFAULT '',
    year               TEXT             NOT NULL DEFAULT '',
    icon               TEXT             NOT NULL DEFAULT '',
    hasNotesChart      BOOLEAN          NOT NULL DEFAULT 0,
    hasNotesMid        BOOLEAN          NOT NULL DEFAULT 0,
    hasValidDifficulty BOOLEAN          NOT NULL DEFAULT 0,
    instruments        TEXT             NOT NULL DEFAULT '{}',
    allowlisted        BOOLEAN          NOT NULL DEFAULT 0,
    charter            TEXT             NOT NULL DEFAULT '',
    archived           BOOLEAN          NOT NULL DEFAULT 0,
    audioCodec         TEXT             NOT NULL DEFAULT '',
    audioBitrate       INTEGER          NOT NULL DEFAULT 0,
    addedAt            INTEGER          NOT NULL DEFAULT 0,  -- Unix seconds.
    generated          TEXT             NOT NULL DEFAULT '', -- Chart sections CMM generated, comma-separated.
    downloadURL        TEXT             NOT NULL DEFAULT '',
    downloadHash       TEXT             NOT NULL DEFAULT '',
    downloadSource     TEXT             NOT NULL DEFAULT '',
    chartHash          TEXT             NOT NULL DEFAULT '', -- A fingerprint of the song's notes file.
    FOREIGN KEY (libraryID) REFERENCES libraries (id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX idx_songs_library_id_directory ON songs (libraryID, directory);

CREATE INDEX songs_addedAt ON songs (addedAt);
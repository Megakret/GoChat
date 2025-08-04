drop table if exists users;
create table users
(
	username varchar(80) primary key,
	password_hash bytea
);


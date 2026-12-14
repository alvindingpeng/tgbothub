ALTER TABLE interaction_configs
    DROP CONSTRAINT interaction_configs_bot_id_chat_id_fkey,
    ADD CONSTRAINT interaction_configs_bot_id_chat_id_fkey
        FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE interaction_versions
    DROP CONSTRAINT interaction_versions_bot_id_chat_id_fkey,
    ADD CONSTRAINT interaction_versions_bot_id_chat_id_fkey
        FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE commerce_stores
    DROP CONSTRAINT commerce_stores_bot_id_chat_id_fkey,
    ADD CONSTRAINT commerce_stores_bot_id_chat_id_fkey
        FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE commerce_orders
    DROP CONSTRAINT commerce_orders_bot_id_chat_id_fkey,
    ADD CONSTRAINT commerce_orders_bot_id_chat_id_fkey
        FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON UPDATE CASCADE ON DELETE RESTRICT;

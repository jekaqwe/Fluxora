-- Keep historical account and credit-product bank labels aligned with the canonical bank list.
UPDATE accounts
SET bank_name = CASE lower(trim(bank_name))
    WHEN 'сбербанк' THEN 'СберБанк'
    WHEN 'сбербанк россии' THEN 'СберБанк'
    WHEN 'втб банк' THEN 'ВТБ'
    WHEN 'тинькофф' THEN 'Т-Банк'
    WHEN 'тинькофф банк' THEN 'Т-Банк'
    WHEN 'альфа' THEN 'Альфа-Банк'
    WHEN 'промсвязьбанк' THEN 'ПСБ'
    WHEN 'промсвязь' THEN 'ПСБ'
    WHEN 'псб' THEN 'ПСБ'
    WHEN 'почта' THEN 'Почта Банк'
    WHEN 'почтабанк' THEN 'Почта Банк'
    WHEN 'отп' THEN 'ОТП Банк'
    WHEN 'озон банк' THEN 'OZON Банк'
    WHEN 'озонбанк' THEN 'OZON Банк'
    WHEN 'озон' THEN 'OZON Банк'
    WHEN 'яндекс' THEN 'Яндекс Банк'
    ELSE bank_name
END
WHERE bank_name IS NOT NULL;

UPDATE credit_products
SET bank_name = CASE lower(trim(bank_name))
    WHEN 'сбербанк' THEN 'СберБанк'
    WHEN 'сбербанк россии' THEN 'СберБанк'
    WHEN 'втб банк' THEN 'ВТБ'
    WHEN 'тинькофф' THEN 'Т-Банк'
    WHEN 'тинькофф банк' THEN 'Т-Банк'
    WHEN 'альфа' THEN 'Альфа-Банк'
    WHEN 'промсвязьбанк' THEN 'ПСБ'
    WHEN 'промсвязь' THEN 'ПСБ'
    WHEN 'псб' THEN 'ПСБ'
    WHEN 'почта' THEN 'Почта Банк'
    WHEN 'почтабанк' THEN 'Почта Банк'
    WHEN 'отп' THEN 'ОТП Банк'
    WHEN 'озон банк' THEN 'OZON Банк'
    WHEN 'озонбанк' THEN 'OZON Банк'
    WHEN 'озон' THEN 'OZON Банк'
    WHEN 'яндекс' THEN 'Яндекс Банк'
    ELSE bank_name
END
WHERE bank_name IS NOT NULL;

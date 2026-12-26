-- A formula no longer names the cost. One that starts with a percentage starts from the
-- cost, and one that starts with an amount does not use it. The formulas are rewritten
-- so that each one gives the same price as before:
--
--   +cost +3000bp      ->  +3000bp            the cost is understood
--   +2500bp +cost      ->  +2500bp
--   +cost +100c        ->  +0bp +100c         0% says to start from the cost
--   +2500bp +100000c   ->  +100000c +2500bp   it did not use the cost
--
-- The few that cannot be written in the new way, such as one that adds the cost twice,
-- leave their products without a formula, which the inventory shows as "Sin precio".

CREATE TABLE old_terms (
    formula     TEXT NOT NULL,
    position    INTEGER NOT NULL,
    term        TEXT NOT NULL,
    variable_id TEXT,
    PRIMARY KEY (formula, position)
) STRICT;

INSERT INTO old_terms (formula, position, term, variable_id)
SELECT formula, key, value, CASE WHEN value LIKE '%}' THEN substr(value, 3, length(value) - 3) END
FROM (SELECT formula FROM products WHERE formula IS NOT NULL UNION SELECT formula FROM variables),
     json_each('["' || replace(formula, ' ', '","') || '"]');

-- What each variable is once the variables inside it are replaced.
CREATE TABLE old_variables (
    id                  TEXT PRIMARY KEY,
    starts_with_percent INTEGER NOT NULL,
    only_percents       INTEGER NOT NULL,
    uses_cost           INTEGER NOT NULL
) STRICT;

INSERT INTO old_variables (id, starts_with_percent, only_percents, uses_cost)
WITH RECURSIVE
    contents(id, formula) AS (
        SELECT id, formula FROM variables
        UNION
        SELECT contents.id, variables.formula
        FROM contents
        JOIN old_terms ON old_terms.formula = contents.formula
        JOIN variables ON variables.id = old_terms.variable_id
    ),
    beginnings(id, formula) AS (
        SELECT id, formula FROM variables
        UNION
        SELECT beginnings.id, variables.formula
        FROM beginnings
        JOIN old_terms ON old_terms.formula = beginnings.formula AND old_terms.position = 0
        JOIN variables ON variables.id = old_terms.variable_id
    )
SELECT id,
       EXISTS (SELECT 1 FROM beginnings JOIN old_terms USING (formula)
               WHERE beginnings.id = variables.id AND position = 0 AND (term LIKE '%bp' OR term LIKE '_cost')),
       NOT EXISTS (SELECT 1 FROM contents JOIN old_terms USING (formula)
                   WHERE contents.id = variables.id AND variable_id IS NULL AND term NOT LIKE '%bp'),
       EXISTS (SELECT 1 FROM contents JOIN old_terms USING (formula)
               WHERE contents.id = variables.id AND term LIKE '_cost')
FROM variables;

CREATE TABLE old_kinds (
    formula             TEXT NOT NULL,
    position            INTEGER NOT NULL,
    term                TEXT NOT NULL,
    -- 'percent', 'amount', 'cost', 'uses cost', or 'mixed' for any other variable.
    kind                TEXT NOT NULL,
    starts_with_percent INTEGER NOT NULL,
    PRIMARY KEY (formula, position)
) STRICT;

INSERT INTO old_kinds (formula, position, term, kind, starts_with_percent)
SELECT formula, position, term,
       CASE
           WHEN uses_cost THEN 'uses cost'
           WHEN only_percents OR term LIKE '%bp' THEN 'percent'
           WHEN variable_id IS NOT NULL THEN 'mixed'
           WHEN term LIKE '_cost' THEN 'cost'
           ELSE 'amount'
       END,
       coalesce(starts_with_percent, term LIKE '%bp')
FROM old_terms
LEFT JOIN old_variables ON old_variables.id = old_terms.variable_id;

-- NULL if it cannot be written in the new way.
CREATE TABLE new_formulas (
    formula     TEXT PRIMARY KEY,
    of_product  TEXT,
    of_variable TEXT
) STRICT;

INSERT INTO new_formulas (formula, of_product, of_variable)
WITH
    counted AS (
        SELECT formula,
               sum(kind = 'cost') AS costs,
               sum(kind = 'uses cost') AS variables_with_cost,
               min(CASE WHEN term = '+cost' THEN position END) AS cost_at,
               min(CASE WHEN kind <> 'percent' THEN position END) AS base_at
        FROM old_kinds
        GROUP BY formula
    ),
    described AS (
        SELECT counted.*,
               (SELECT count(DISTINCT kind) FROM old_kinds AS k WHERE k.formula = counted.formula AND position < cost_at) AS kinds_before,
               (SELECT kind FROM old_kinds AS k WHERE k.formula = counted.formula AND position = 0) AS first_kind,
               (SELECT starts_with_percent FROM old_kinds AS k WHERE k.formula = counted.formula AND position = 0) AS starts_with_percent,
               (SELECT starts_with_percent FROM old_kinds AS k WHERE k.formula = counted.formula AND position = 1) AS continues_with_percent,
               (SELECT kind FROM old_kinds AS k WHERE k.formula = counted.formula AND position = base_at) AS base_kind,
               (SELECT term FROM old_kinds AS k WHERE k.formula = counted.formula AND position = base_at) AS base,
               (SELECT group_concat(term, ' ') FROM (SELECT term FROM old_kinds AS k
                WHERE k.formula = counted.formula AND position <> cost_at ORDER BY position)) AS without_cost,
               (SELECT group_concat(term, ' ') FROM (SELECT term FROM old_kinds AS k
                WHERE k.formula = counted.formula AND position <> base_at ORDER BY position)) AS without_base
        FROM counted
    ),
    from_cost AS (
        SELECT *,
               CASE
                   WHEN costs <> 1 OR cost_at IS NULL OR variables_with_cost > 0 THEN NULL
                   WHEN cost_at = 0 AND continues_with_percent THEN without_cost
                   WHEN cost_at = 0 THEN '+0bp' || coalesce(' ' || without_cost, '')
                   WHEN kinds_before = 1 AND first_kind = 'percent' THEN without_cost
                   WHEN kinds_before = 1 AND first_kind = 'amount' THEN '+0bp ' || without_cost
               END AS converted
        FROM described
    )
SELECT formula,
       CASE
           WHEN costs > 0 THEN converted
           WHEN variables_with_cost > 0 THEN CASE WHEN variables_with_cost = 1 AND first_kind = 'uses cost' THEN formula END
           WHEN base_at IS NULL OR NOT starts_with_percent THEN formula
           WHEN base_kind = 'amount' THEN base || ' ' || without_base
       END,
       CASE
           WHEN costs > 0 THEN converted
           WHEN variables_with_cost > 0 THEN CASE WHEN variables_with_cost = 1 AND first_kind = 'uses cost' THEN formula END
           ELSE formula
       END
FROM from_cost;

-- A product also loses its formula if a variable that it uses could not be rewritten.
UPDATE products
SET formula = CASE
    WHEN formula IN (
        WITH RECURSIVE broken(formula) AS (
            SELECT formula FROM new_formulas WHERE of_variable IS NULL AND formula IN (SELECT formula FROM variables)
            UNION
            SELECT old_terms.formula
            FROM broken
            JOIN variables ON variables.formula = broken.formula
            JOIN old_terms ON old_terms.variable_id = variables.id
        )
        SELECT formula FROM broken
    ) THEN NULL
    ELSE (SELECT of_product FROM new_formulas WHERE new_formulas.formula = products.formula)
END
WHERE formula IS NOT NULL;

UPDATE variables
SET formula = coalesce((SELECT of_variable FROM new_formulas WHERE new_formulas.formula = variables.formula), '+0bp');

DROP TABLE new_formulas;
DROP TABLE old_kinds;
DROP TABLE old_variables;
DROP TABLE old_terms;

-- Names are always in capitals. upper() only knows the letters of English.
UPDATE variables
SET name = replace(replace(replace(replace(replace(replace(replace(
    upper(name), 'á', 'Á'), 'é', 'É'), 'í', 'Í'), 'ó', 'Ó'), 'ú', 'Ú'), 'ü', 'Ü'), 'ñ', 'Ñ');

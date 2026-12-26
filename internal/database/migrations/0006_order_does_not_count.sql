-- The order of a formula stops counting: with any percentage, the price is the cost with
-- the percentages, plus the amounts. The products where a percentage came after an amount
-- would change their price, so they keep the one that they had, as a fixed one.

UPDATE products
SET formula = '+' || kept.price || 'c'
FROM (
    WITH RECURSIVE
        -- Calculates in the old way. It takes one term at a time from what is left to do,
        -- where a variable leaves its own terms, with the signs changed if it is
        -- subtracted. Every term has a space before, which tells its sign from the
        -- hyphens of the IDs. The term is NULL between one and the next. The total is NULL
        -- without the cost that it needs.
        steps(id, cost, todo, term, total, started, has_amount, changes) AS (
            SELECT id, cost_cents, ' ' || formula || ' ', NULL, NULL, 0, 0, 0
            FROM products
            WHERE formula IS NOT NULL

            UNION ALL
            SELECT id, cost,
                   substr(todo, 1 + instr(substr(todo, 2), ' ')),
                   substr(todo, 2, instr(substr(todo, 2), ' ') - 1),
                   total, started, has_amount, changes
            FROM steps
            WHERE term IS NULL AND todo <> ' '

            UNION ALL
            SELECT steps.id, cost,
                   CASE
                       WHEN variables.id IS NULL THEN todo
                       WHEN term LIKE '+%' THEN ' ' || formula || todo
                       ELSE replace(replace(replace(' ' || formula, ' +', ' ~'), ' -', ' +'), ' ~', ' -') || todo
                   END,
                   NULL,
                   CASE
                       WHEN variables.id IS NOT NULL THEN total
                       WHEN term LIKE '%bp'
                           THEN CASE WHEN started THEN total ELSE cost END * (10000 + CAST(rtrim(term, 'bp') AS INTEGER)) / 10000.0
                       ELSE CASE WHEN started THEN total ELSE 0 END + CAST(rtrim(term, 'c') AS INTEGER)
                   END,
                   started OR variables.id IS NULL,
                   has_amount OR term LIKE '%c',
                   changes OR (has_amount AND term LIKE '%bp')
            FROM steps
            LEFT JOIN variables ON term LIKE '%}' AND variables.id = substr(term, 3, length(term) - 3)
            WHERE term IS NOT NULL
        )
    -- The nudge makes up for halves that a binary fraction leaves just below.
    SELECT id, CAST(round(total + 0.000001) AS INTEGER) AS price
    FROM steps
    WHERE term IS NULL AND todo = ' ' AND changes AND total >= 0 AND round(total + 0.000001) <= 99999999999
) AS kept
WHERE kept.id = products.id;

package dev.pages.tractledger;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.time.OffsetDateTime;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.function.Function;

/** An object of the API. It keeps the fields that this version does not know: see {@link #get}. */
public abstract class Item {
    private final Map<String, Object> fields;

    Item() {
        this(new LinkedHashMap<>());
    }

    Item(Map<String, Object> fields) {
        this.fields = fields;
    }

    /** A field by its name in the API, or null. */
    public final Object get(String name) {
        return fields.get(name);
    }

    /** Sets a field by its name in the API. Null leaves it out. */
    final void set(String name, Object value) {
        if (value == null) fields.remove(name);
        else fields.put(name, value);
    }

    /** Every field, by its name in the API. */
    public final Map<String, Object> asMap() {
        return Collections.unmodifiableMap(fields);
    }

    @Override
    public final String toString() {
        return Json.write(this);
    }

    @Override
    public final boolean equals(Object other) {
        return other != null && other.getClass() == getClass() && ((Item) other).fields.equals(fields);
    }

    @Override
    public final int hashCode() {
        return Objects.hash(getClass(), fields);
    }

    // JSON gives Map, List, String, BigInteger, BigDecimal and Boolean. Somebody who sets a
    // field gives the type of the field, and reads back the same.

    static String textOf(Object value) {
        return value == null ? null : value.toString();
    }

    static BigInteger big(Object value) {
        if (value instanceof BigDecimal d) return d.toBigIntegerExact();
        return value instanceof Long n ? BigInteger.valueOf(n) : (BigInteger) value;
    }

    static Long whole(Object value) {
        BigInteger n = big(value);
        return n == null ? null : Long.valueOf(n.longValueExact());
    }

    static BigDecimal number(Object value) {
        return value instanceof BigInteger n ? new BigDecimal(n) : (BigDecimal) value;
    }

    static OffsetDateTime time(Object value) {
        return value instanceof String s ? (s.isEmpty() ? null : OffsetDateTime.parse(s)) : (OffsetDateTime) value;
    }

    @SuppressWarnings("unchecked")
    static Map<String, Object> objectOf(Object value) {
        return value instanceof Item i ? i.fields : (Map<String, Object>) value;
    }

    @SuppressWarnings("unchecked")
    static <T extends Item> T made(Object value, Function<Map<String, Object>, T> make) {
        return value instanceof Item ? (T) value : value == null ? null : make.apply(objectOf(value));
    }

    /** A list that is null in the answer is an empty one. */
    static <T> List<T> listed(Object value, Function<Object, T> read) {
        return value == null ? List.of() : ((List<?>) value).stream().map(x -> read.apply(x)).toList();
    }
}

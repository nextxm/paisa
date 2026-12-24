package com.paisa.android.domain

import java.text.NumberFormat
import java.util.Currency
import java.util.Locale

object CurrencyFormatter {
    fun format(amount: Double, currencyCode: String = "USD", localeTag: String = "en-US"): String {
        return try {
            val locale = Locale.forLanguageTag(localeTag.ifBlank { "en-US" })
            val formatter = NumberFormat.getCurrencyInstance(locale)
            if (currencyCode.isNotBlank()) {
                formatter.currency = Currency.getInstance(currencyCode.uppercase(Locale.US))
            }
            formatter.maximumFractionDigits = 0
            formatter.format(amount)
        } catch (_: Exception) {
            "${currencyCode.ifBlank { "$" }} ${String.format(Locale.US, "%,.0f", amount)}"
        }
    }

    fun formatPercent(ratio: Double): String {
        return String.format(Locale.US, "%.1f%%", ratio * 100.0)
    }
}

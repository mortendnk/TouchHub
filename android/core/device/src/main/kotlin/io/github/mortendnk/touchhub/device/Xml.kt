package io.github.mortendnk.touchhub.device

import org.w3c.dom.Element
import org.w3c.dom.Node
import java.io.ByteArrayInputStream
import javax.xml.parsers.DocumentBuilderFactory

/** Minimal DOM helpers for the SoundTouch XML API (works on Android and the JVM). */
internal object Xml {
    private val factory: DocumentBuilderFactory = DocumentBuilderFactory.newInstance().apply {
        isNamespaceAware = false
        // No external entities: the XML comes from devices on the LAN.
        runCatching { setFeature("http://apache.org/xml/features/disallow-doctype-decl", true) }
        runCatching { setFeature("http://xml.org/sax/features/external-general-entities", false) }
        isExpandEntityReferences = false
    }

    fun parse(xml: String): Element {
        val builder = synchronized(factory) { factory.newDocumentBuilder() }
        return builder.parse(ByteArrayInputStream(xml.toByteArray(Charsets.UTF_8))).documentElement
    }

    fun escape(s: String): String = buildString {
        for (c in s) {
            when (c) {
                '&' -> append("&amp;")
                '<' -> append("&lt;")
                '>' -> append("&gt;")
                '"' -> append("&quot;")
                '\'' -> append("&apos;")
                else -> append(c)
            }
        }
    }
}

internal fun Element.child(name: String): Element? {
    val nodes = childNodes
    for (i in 0 until nodes.length) {
        val n = nodes.item(i)
        if (n.nodeType == Node.ELEMENT_NODE && n.nodeName == name) return n as Element
    }
    return null
}

internal fun Element.children(name: String): List<Element> {
    val out = mutableListOf<Element>()
    val nodes = childNodes
    for (i in 0 until nodes.length) {
        val n = nodes.item(i)
        if (n.nodeType == Node.ELEMENT_NODE && n.nodeName == name) out += n as Element
    }
    return out
}

internal fun Element.text(name: String): String? = child(name)?.textContent?.trim()?.takeIf { it.isNotEmpty() }

internal fun Element.attr(name: String): String? = getAttribute(name).takeIf { it.isNotEmpty() }

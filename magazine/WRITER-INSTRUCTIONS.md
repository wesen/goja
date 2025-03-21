# GOJA INSIDER - Writer's Instructions

## Overview

This document provides comprehensive guidance for writers creating technical articles for the GOJA INSIDER magazine. Each article should deliver in-depth technical content about Goja's implementation, aimed at senior engineers who want to understand the internals of JavaScript engines written in Go.

## Article Research Process

### 1. Codebase Exploration

Before writing an article, thoroughly explore the Goja codebase:

1. **Initial Assessment**: Begin by examining core files related to your topic (e.g., for the object model, start with `object.go`, `object_goreflect.go`).

2. **Code Structure Analysis**: Use these terminal commands to explore the codebase:
   ```bash
   # Get an overview of directory structure
   ls -la
   
   # Find files related to your topic (e.g., for RegExp)
   find . -name "*regexp*.go"
   
   # Look for test files to understand usage patterns
   find . -name "*_test.go"
   
   # Search for specific functions or patterns
   grep -r "functionName" --include="*.go" .
   ```

3. **Deep Reading**: For each key file:
   - Read the struct definitions to understand the data model
   - Examine interfaces to understand abstraction boundaries
   - Follow execution flow by looking at public methods first, then implementation details
   - Look at test files to understand expected behavior

4. **Supplementary Research**: Use web search to find:
   - ECMAScript specifications related to your topic
   - Blog posts or GitHub discussions about Goja
   - Academic papers on JavaScript engine implementation (for concepts like JIT compilation)

### 2. Identifying Key Technical Aspects

For each topic, identify these core elements:

- **Technical Challenges**: What makes this component difficult to implement?
- **Design Decisions**: How did Goja's authors choose to address the challenges?
- **Performance Considerations**: How does the implementation optimize for speed/memory?
- **Go-Specific Approaches**: How does the implementation leverage Go's strengths?
- **ECMAScript Compliance**: How does the implementation adhere to the specification?

## Article Structure

### 1. Template Format

Each article follows the HTML template structure found in existing articles. Key sections include:

- **Header**: Category and chapter numbering
- **Title**: Engaging headline and subheadline
- **Opening Paragraphs**: Technical overview and significance
- **Feature List**: 5-7 key points about the implementation
- **Main Content Sections**: In-depth technical exploration with supporting visuals
- **Code Snippets**: Strategically placed code excerpts as blockquotes
- **Conclusion**: Practical significance and context in the larger system

### 2. Writing Style Guidelines

- **Technical Precision**: Ensure all technical claims are accurate and verifiable in the codebase
- **Depth with Clarity**: Write for senior engineers, but maintain clarity through well-structured explanations
- **Visual Support**: Use diagrams and code snippets to illustrate complex concepts
- **Engaging Voice**: Maintain an authoritative but engaging voice that conveys enthusiasm for the technical details
- **Progressive Disclosure**: Start with high-level concepts, then progressively reveal implementation details
- **Contextual Relevance**: Explain how each component interacts with the larger Goja system

## HTML Magazine Format Guide

### 1. Basic Structure

All articles use a consistent HTML structure to maintain the magazine's visual identity:

```html
<header>
  <div class="category"><span>Topic Category</span></div>
</header>
<div class="wrapper">
  <aside>
    <div class="chapter">
      <h1>N</h1> <!-- Article number -->
    </div>
  </aside>
  <article>
    <div class="chapter">
      <h1>N</h1> <!-- Repeated article number -->
    </div>
    <h2 class="title">Main Title: <br />Subtitle That Elaborates</h2>
    <div class="cover-img"><img src="path/to/image.jpg" alt="Descriptive alt text" /></div>
    
    <!-- Article content sections follow -->
  </article>
</div>
```

### 2. Content Section Types

#### Opening Section
The first content section uses the `first` class and should contain:
```html
<div class="content first">
  <p>Introductory paragraph that hooks the reader...</p>
  <p>Second paragraph providing overview...</p>
  
  <ul>
    <li>First key point about the implementation</li>
    <li>Second key point about the implementation</li>
    <!-- 3-5 more list items -->
  </ul>
  
  <p>Concluding paragraph of the introduction...</p>
</div>
<hr class="flourish" /> <!-- Decorative separator -->
```

#### Standard Content Sections
For the main body of the article:
```html
<div class="content">
  <h3>Section Heading</h3>
  <p>Content paragraphs...</p>
  
  <h4>Subsection Heading</h4>
  <p>More detailed content...</p>
</div>
```

#### Two-Column Layout
For sections that benefit from a two-column layout:
```html
<div class="content two col">
  <p>Opening paragraph spanning both columns...</p>
  
  <h4>Subsection Title</h4>
  <ul>
    <li><strong>Feature:</strong> Description of the feature</li>
    <!-- More list items -->
  </ul>
  
  <p>Concluding paragraphs...</p>
</div>
```

### 3. Visual Elements

#### Images
Images can be positioned in different ways:

```html
<!-- Full-width cover image -->
<div class="cover-img"><img src="https://images.unsplash.com/photo-ID?ixlib=rb-4.0.3&auto=format&fit=crop&w=1200&q=80" alt="Descriptive text" /></div>

<!-- Right-aligned image within text -->
<img class="right" src="https://images.unsplash.com/photo-ID?ixlib=rb-4.0.3&auto=format&fit=crop&w=400&q=80" alt="Description" />

<!-- Left-aligned image within text -->
<img class="left" src="https://images.unsplash.com/photo-ID?ixlib=rb-4.0.3&auto=format&fit=crop&w=400&q=80" alt="Description" />

<!-- Full-width image within content -->
<p><img src="https://images.unsplash.com/photo-ID?ixlib=rb-4.0.3&auto=format&fit=crop&w=1000&q=80" alt="Description" /></p>
```

Image guidelines:
- Cover images should be 1000-1200px wide with 16:9 aspect ratio (use `w=1200` in Unsplash URL)
- Inline images should be 220-400px wide (use `w=400` in Unsplash URL)
- Use high-quality technical diagrams, code visualizations, or conceptual illustrations
- Always use direct Unsplash image URLs with appropriate query parameters for sizing and quality

##### Finding Appropriate Unsplash Images

When searching for images on Unsplash:

1. **Use specific technical search terms** that relate to your article topic:
   - For technical bridges: "network connections", "bridges", "technology bridge"
   - For type systems: "hierarchy", "structure", "programming", "digital connections"
   - For abstract concepts: "abstract technology", "data visualization", "digital connections"

2. **Recommended search combinations**:
   - "[concept] abstract technology"
   - "[concept] digital visualization"
   - "[concept] network connections"
   - "programming [concept] abstract"

3. **Image selection criteria**:
   - Choose images that metaphorically represent technical concepts 
   - Prefer abstract, clean imagery over literal or cluttered photos
   - Select images with appropriate color schemes that complement the magazine style
   - Ensure images have sufficient empty space for text overlay if needed

4. **Unsplash URL formatting**:
   - Always use the full Unsplash URL with parameters: `https://images.unsplash.com/photo-ID?ixlib=rb-4.0.3&auto=format&fit=crop&w=WIDTH&q=QUALITY`
   - Adjust the `w=` parameter to match required dimensions (1200 for cover, 400 for inline)
   - Set appropriate quality with `q=` parameter (80-90 recommended)
   - Include `ixid=` parameter when provided by Unsplash to track usage

5. **Alt text best practices**:
   - Be specific about how the image relates to the technical concept
   - Include keywords related to the section content
   - Keep alt text between 5-15 words for accessibility

#### Blockquotes
Three blockquote styles are available:

```html
<!-- Standard right-aligned blockquote -->
<blockquote class="right">
  "Quote text that highlights a key insight or memorable phrase."
</blockquote>

<!-- Full-width left-aligned blockquote -->
<blockquote class="full left">
  // Code snippet or longer quotation
  // that requires more space and formatting
</blockquote>

<!-- Full-width right-aligned blockquote -->
<blockquote class="full right">
  "Extended quotation or key concept statement that deserves emphasis."
</blockquote>
```

#### Code Elements
For inline code references:
```html
<code>functionName()</code> or <code>fileName.go</code>
```

For code blocks, use the blockquote element with formatting:
```html
<blockquote class="full left">
  type exampleStruct struct {<br />
  &nbsp;&nbsp;field1    Type1<br />
  &nbsp;&nbsp;field2    Type2<br />
  <br />
  &nbsp;&nbsp;// Comment about the code<br />
  &nbsp;&nbsp;nestedField  *NestedType<br />
  }
</blockquote>
```

#### Decorative Elements
Use decorative separators between major sections:
```html
<hr class="flourish" />
```

### 4. Typography Guidelines

- **Titles**: Use sentence case for titles and subtitles
- **Headings**: Use h3 for main sections and h4 for subsections
- **Emphasis**: Use `<strong>` for emphasis within paragraphs and list items
- **Code**: Always use `<code>` tags for code identifiers, file names, and technical terms
- **Lists**: Use unordered lists (`<ul>`) for feature lists and ordered lists (`<ol>`) for sequential steps

### 5. Layout Best Practices

- **Content Flow**: Ensure content flows logically with clear transitions between sections
- **Visual Balance**: Balance text with visual elements (aim for an image every 2-3 paragraphs)
- **White Space**: Use paragraph breaks liberally to avoid text walls
- **Column Consistency**: In two-column sections, ensure content is balanced between columns
- **Image-Text Relationship**: Place images near the text that references them
- **Progressive Complexity**: Start with accessible explanations and increase technical depth as the article progresses

### 6. HTML Validation

Before submission, validate your HTML for common issues:
- Check that all tags are properly closed
- Verify that all images have alt text
- Ensure proper nesting of elements
- Validate that blockquotes and other positioned elements don't break layout
- Test the visual appearance in a browser to ensure proper formatting

## Article Types

### 1. Core Architecture Articles

Focus on fundamental aspects of the engine (VM, compiler, type system). These should:
- Explain the architectural decisions and tradeoffs
- Walk through execution flow with appropriate diagrams
- Compare with approaches taken by other JS engines when relevant

### 2. Feature Implementation Articles

Focus on specific JavaScript features (Promises, RegExp, etc.). These should:
- Reference relevant parts of the ECMAScript specification
- Explain how the specification requirements are met in code
- Highlight any optimizations or clever implementation details

### 3. Integration and Use Case Articles

Focus on practical aspects of embedding Goja. These should:
- Provide concrete examples of integration patterns
- Discuss performance considerations and optimization techniques
- Address common challenges and their solutions

## Technical Content Creation

### 1. Code Excerpts

When including code snippets:
- Select 5-15 lines that illustrate a key concept
- Simplify if needed, but maintain technical accuracy
- Add brief explanatory comments if the code is complex
- Use proper syntax highlighting in HTML (all excerpts are Go code)

Example of code excerpt formatting:

```go
type stash struct {
    values    []Value    // Storage for actual values
    extraArgs []Value    // For function arguments
    names     map[unistring.String]uint32  // Name resolution
    outer     *stash     // Lexical parent environment
    
    // Type of function (if this is a function stash)
    funcType  funcType
}
```

### 2. Technical Diagrams

For concepts that benefit from visual explanation:
- Create diagrams showing the relationship between components
- For execution flow, use sequence diagrams
- For data structures, use entity-relationship diagrams
- Use consistent visual language across all diagrams

### 3. Research Verification

Before finalizing an article:
- Verify all technical claims against the actual code
- Run examples in a test environment if appropriate
- Cross-reference with ECMAScript specification for feature articles
- Have another technical reader review for accuracy

## File Management and Submission

1. **File Naming**: Save articles as `magazine/XX-topic-name.html` where XX is the article number
2. **Images**: Store images in `magazine/images/` with descriptive names
3. **Draft Review**: Submit drafts for technical review before final submission
4. **Final Checklist**:
   - Proofread for technical accuracy
   - Ensure all code snippets are correctly formatted
   - Verify all images are properly referenced
   - Check that the HTML format is consistent with the template

## Code Exploration Examples

To help you understand how to research specific topics, here are examples of key paths to explore for common article subjects:

### VM Architecture
- Primary files: `vm.go`, `compiler.go`
- Key structures: `vm`, `context`, `valueStack`, `stash`
- Key concepts: stack operations, bytecode execution, control flow

### Object Model
- Primary files: `object.go`, `object_goreflect.go`
- Key structures: `Object`, `objectGoReflect`, `propertyDescriptor`
- Key concepts: property access, prototype chain, Go-JS bridge

### Type System
- Primary files: `value.go`, `object.go`
- Key structures: `Value`, various value implementations
- Key concepts: type conversion, boxing/unboxing, reflection

### RegExp Implementation
- Primary files: `regexp.go`, `builtin_regexp.go`
- Key structures: `regexpObject`, `regexpPattern`
- Key concepts: Go regexp adaptation, lastIndex tracking, capturing groups

### Promises
- Primary files: `builtin_promise.go`, `promise.go`
- Key structures: `promiseObject`, `jobCallback`
- Key concepts: microtask queue, promise resolution, async/await

## Conclusion

Creating technical content for GOJA INSIDER requires a deep understanding of both JavaScript engine concepts and the specific implementation details in Goja. By following these guidelines, you'll create articles that provide substantial value to senior engineers interested in JavaScript engine internals.

Remember that the goal is to create content that is both technically precise and engaging to read. The best technical articles make complex concepts accessible without oversimplifying the underlying engineering.

If you have questions about specific technical details or need clarification on any aspect of the writing process, please contact the editor-in-chief. 
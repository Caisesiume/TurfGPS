export default function PrivateAccessAlert() {
  return (
    <div role="alert" className="mt-4 rounded-lg border-2 border-amber-700 bg-amber-50 p-4 text-amber-950">
      <p className="mb-2 text-lg font-bold">This route includes private property. Please reconsider this route.</p>
      <p>One possible route needs private access review.</p>
      <p>No stops can be shown.</p>
    </div>
  )
}
